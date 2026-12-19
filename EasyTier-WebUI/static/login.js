// 当前目录前缀（含尾斜杠）：兼容 nginx 子路径剥离反代（如 /cli/）
const BASE = location.pathname.replace(/[^/]*$/, '')

document.getElementById('f').onsubmit = async e => {
 e.preventDefault()
 const f = e.target, err = document.getElementById('err'), go = document.getElementById('go')
 err.hidden = true; go.disabled = true
 try {
  const r = await fetch(BASE + 'api/login', {method:'POST', headers:{'Content-Type':'application/json'},
   body: JSON.stringify({Name: f.name.value.trim(), Pass: f.pass.value})})
  if (r.ok) { location.href = BASE; return }
  err.textContent = (r.status === 401 ? '账号或密码错误' : (await r.text()) || '登录失败')
  err.hidden = false
 } catch { err.textContent = '网络错误'; err.hidden = false }
 go.disabled = false
}
