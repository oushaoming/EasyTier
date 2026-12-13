use std::os::windows::io::{FromRawHandle, OwnedHandle};

use windows::{
    Win32::{
        Devices::DeviceAndDriverInstallation::{
            CM_LOCATE_DEVNODE_NORMAL, CM_Locate_DevNodeW, CR_NO_SUCH_DEVNODE, CR_SUCCESS,
        },
        Foundation::{ERROR_ALREADY_EXISTS, GetLastError, HLOCAL, LocalFree},
        Security::{
            Authorization::{
                ConvertStringSecurityDescriptorToSecurityDescriptorW, SDDL_REVISION_1,
            },
            PSECURITY_DESCRIPTOR, SECURITY_ATTRIBUTES,
        },
        System::LibraryLoader::{GetModuleHandleW, GetProcAddress, LoadLibraryW},
        System::Threading::{CreateMutexExW, SYNCHRONIZATION_SYNCHRONIZE},
    },
    core::{GUID, HSTRING, PCWSTR, s, w},
};
use winreg::{RegKey, enums::HKEY_LOCAL_MACHINE};

fn reserve_name(name: &str) -> anyhow::Result<Option<OwnedHandle>> {
    let identity = uuid::Uuid::new_v5(&uuid::Uuid::NAMESPACE_URL, name.to_lowercase().as_bytes());
    let object_name = HSTRING::from(format!("Global\\EasyTier.TunName.{identity}"));
    // Reserve the name by the object's lifetime, without thread ownership or
    // waiting. Windows also closes the handle if the process is terminated.
    let (handle, existed) = unsafe {
        // Service and desktop processes must be able to detect each other's
        // reservations. Grant SYNCHRONIZE only, without modification rights.
        let mut descriptor = PSECURITY_DESCRIPTOR::default();
        ConvertStringSecurityDescriptorToSecurityDescriptorW(
            w!("D:(A;;0x00100000;;;WD)"),
            SDDL_REVISION_1,
            &mut descriptor,
            None,
        )?;
        let attributes = SECURITY_ATTRIBUTES {
            nLength: std::mem::size_of::<SECURITY_ATTRIBUTES>() as u32,
            lpSecurityDescriptor: descriptor.0,
            ..Default::default()
        };
        let result = CreateMutexExW(
            Some(&attributes),
            &object_name,
            0,
            SYNCHRONIZATION_SYNCHRONIZE.0,
        );
        let existed = GetLastError() == ERROR_ALREADY_EXISTS;
        LocalFree(Some(HLOCAL(descriptor.0)));
        let handle = result?;
        (OwnedHandle::from_raw_handle(handle.0), existed)
    };
    Ok((!existed).then_some(handle))
}

pub(crate) fn tun_device_guid(name: &str) -> uuid::Uuid {
    let identity = format!("https://easytier.rs/wintun/{}", name.to_lowercase());
    uuid::Uuid::new_v5(&uuid::Uuid::NAMESPACE_URL, identity.as_bytes())
}

/// Delete a wintun adapter by name, best effort.
///
/// A stale adapter left by a previous run can make later configuration steps
/// fail with ERROR_NOT_FOUND on Windows 7, so remove it on startup and
/// shutdown to keep the device state clean.
pub(crate) fn delete_stale_wintun_adapter(name: &str, force_close: bool) -> anyhow::Result<()> {
    unsafe {
        let module = match GetModuleHandleW(w!("wintun.dll")) {
            Ok(module) => module,
            Err(_) => LoadLibraryW(w!("wintun.dll"))?,
        };
        let Some(open_adapter) = GetProcAddress(module, s!("WintunOpenAdapterW")) else {
            anyhow::bail!("WintunOpenAdapterW not found in wintun.dll");
        };
        let Some(close_adapter) = GetProcAddress(module, s!("WintunCloseAdapterW")) else {
            anyhow::bail!("WintunCloseAdapterW not found in wintun.dll");
        };
        let Some(delete_adapter) = GetProcAddress(module, s!("WintunDeleteAdapterW")) else {
            anyhow::bail!("WintunDeleteAdapterW not found in wintun.dll");
        };
        let open_adapter: unsafe extern "system" fn(*const GUID, PCWSTR) -> *mut core::ffi::c_void =
            std::mem::transmute(open_adapter);
        let close_adapter: unsafe extern "system" fn(*mut core::ffi::c_void) =
            std::mem::transmute(close_adapter);
        let delete_adapter: unsafe extern "system" fn(PCWSTR, i32, *mut i32) -> i32 =
            std::mem::transmute(delete_adapter);

        let wide_name = HSTRING::from(name);
        let adapter = open_adapter(std::ptr::null(), PCWSTR(wide_name.as_ptr()));
        if adapter.is_null() {
            // No adapter with this name exists; nothing to clean up.
            return Ok(());
        }
        close_adapter(adapter);
        let mut reboot_required = 0;
        if delete_adapter(
            PCWSTR(wide_name.as_ptr()),
            force_close as i32,
            &mut reboot_required,
        ) == 0
        {
            anyhow::bail!(
                "failed to delete wintun adapter {name}: {:?}",
                GetLastError()
            );
        }
    }
    Ok(())
}

fn interface_name_conflicts(name: &str) -> anyhow::Result<bool> {
    // IP interface tables can retain removed adapters after process exit.
    // Check the device tree: disabled devices still occupy their names, but
    // nonpresent devices left by a terminated process do not.
    let network = RegKey::predef(HKEY_LOCAL_MACHINE).open_subkey(
        r"SYSTEM\CurrentControlSet\Control\Network\{4D36E972-E325-11CE-BFC1-08002BE10318}",
    )?;
    let expected_guid = format!("{{{}}}", tun_device_guid(name));
    for guid in network.enum_keys() {
        let guid = guid?;
        // The caller holds the name reservation, so another EasyTier instance
        // cannot use this identity. Let rust-tun reopen or recreate it even if
        // Windows retained an incomplete Connection key.
        if guid.eq_ignore_ascii_case(&expected_guid) {
            continue;
        }
        let connection = match network.open_subkey(format!(r"{}\Connection", guid)) {
            Ok(key) => key,
            Err(err) if err.kind() == std::io::ErrorKind::NotFound => continue,
            Err(err) => return Err(err.into()),
        };
        let existing_name: String = match connection.get_value("Name") {
            Ok(name) => name,
            Err(err) if err.kind() == std::io::ErrorKind::NotFound => continue,
            Err(err) => return Err(err.into()),
        };
        if !existing_name.eq_ignore_ascii_case(name) {
            continue;
        }
        let instance_id: String = match connection.get_value("PnpInstanceID") {
            Ok(id) => id,
            Err(err) if err.kind() == std::io::ErrorKind::NotFound => {
                // The name exists, but device presence cannot be verified.
                // Keep it occupied rather than risk a name collision.
                return Ok(true);
            }
            Err(err) => return Err(err.into()),
        };
        let mut dev_inst = 0;
        let result = unsafe {
            CM_Locate_DevNodeW(
                &mut dev_inst,
                &HSTRING::from(instance_id),
                CM_LOCATE_DEVNODE_NORMAL,
            )
        };
        match result {
            CR_SUCCESS => return Ok(true),
            CR_NO_SUCH_DEVNODE => continue,
            _ => anyhow::bail!("failed to locate network device {name}: {result:?}"),
        }
    }
    Ok(false)
}

pub(crate) fn reserve_tun_name(requested: &str) -> anyhow::Result<(String, OwnedHandle)> {
    if !requested.is_empty() {
        let handle = reserve_name(requested)?
            .ok_or_else(|| anyhow::anyhow!("TUN name {requested} is already in use"))?;
        return Ok((requested.to_owned(), handle));
    }

    for index in 1..=u32::MAX {
        let name = format!("et_{index}");
        let Some(handle) = reserve_name(&name)? else {
            continue;
        };
        if !interface_name_conflicts(&name)? {
            return Ok((name, handle));
        }
    }
    anyhow::bail!("no unused TUN name available")
}

#[cfg(test)]
mod tests {
    use super::reserve_tun_name;
    use std::sync::{Arc, Barrier};

    #[test]
    fn explicit_name_reservation_is_case_insensitive_and_released() {
        let name = format!("et_test_reserve_{}", uuid::Uuid::new_v4().simple());
        let reservation = reserve_tun_name(&name).unwrap();
        let error = reserve_tun_name(&name.to_uppercase()).unwrap_err();
        assert!(error.to_string().contains("is already in use"));
        drop(reservation);
        assert!(reserve_tun_name(&name).is_ok());
    }

    #[test]
    fn concurrent_default_names_are_unique_and_reuse_vacant_slots() {
        let barrier = Arc::new(Barrier::new(8));
        let mut reservations = std::thread::scope(|scope| {
            let threads: Vec<_> = (0..8)
                .map(|_| {
                    let barrier = barrier.clone();
                    scope.spawn(move || {
                        barrier.wait();
                        reserve_tun_name("").unwrap()
                    })
                })
                .collect();
            threads
                .into_iter()
                .map(|thread| thread.join().unwrap())
                .collect::<Vec<_>>()
        });
        reservations.sort_by_key(|(name, _)| name[3..].parse::<u32>().unwrap());
        assert!(
            reservations
                .windows(2)
                .all(|names| names[0].0 != names[1].0)
        );

        let (name, handle) = reservations.remove(0);
        drop(handle);
        let reused = reserve_tun_name("").unwrap();
        assert_eq!(reused.0, name);
    }
}
