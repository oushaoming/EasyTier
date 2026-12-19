package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"regexp"
	"sync"
	"time"
)

// 账号与会话管理。密码使用 PBKDF2-HMAC-SHA256 加盐哈希（标准库实现，
// 无第三方依赖），accounts.json 与主程序同目录、权限 0600。

const (
	cookieName       = "etui_session"
	sessionTTL       = 24 * time.Hour
	pbkdf2Iter       = 100000
	keyLen           = 32
	defaultAdminPass = "admin123"
)

type User struct {
	Name  string `json:"name"`
	Salt  string `json:"salt"`
	Hash  string `json:"hash"`
	Admin bool   `json:"admin"`
	// Role 为 viewer（只读）/ operator（日常运维）；空值视为 operator。
	// Admin 为 true 时始终具有 admin 角色（兼容旧账号文件）。
	Role string `json:"role,omitempty"`
	// MustChange 为 true 时该账号登录后只能修改密码，改完才能使用其他功能
	MustChange bool `json:"mustChangePassword,omitempty"`
}
type accountStore struct {
	Users []User `json:"users"`
}

var (
	accountsPath  string
	sessionMu     sync.Mutex
	sessionTokens = map[string]time.Time{} // token -> 过期时间
	userPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{2,32}$`)
)

func pbkdf2Key(pass string, salt []byte) []byte {
	prf := func(data []byte) []byte {
		h := hmac.New(sha256.New, []byte(pass))
		h.Write(data)
		return h.Sum(nil)
	}
	t := prf(salt)
	u := make([]byte, len(t))
	copy(u, t)
	for i := 1; i < pbkdf2Iter; i++ {
		u = prf(u)
		for j := range t {
			t[j] ^= u[j]
		}
	}
	return t
}

func hashPassword(pass string) (saltHex, hashHex string, err error) {
	salt := make([]byte, 16)
	if _, err = rand.Read(salt); err != nil {
		return
	}
	return hex.EncodeToString(salt), hex.EncodeToString(pbkdf2Key(pass, salt)), nil
}

func checkPassword(u User, pass string) bool {
	salt, e1 := hex.DecodeString(u.Salt)
	want, e2 := hex.DecodeString(u.Hash)
	if e1 != nil || e2 != nil || len(salt) == 0 || len(want) != keyLen {
		return false
	}
	got := pbkdf2Key(pass, salt)
	return subtle.ConstantTimeCompare(got, want) == 1
}

// defaultAdmin 返回使用默认密码 admin123 的内置管理员（要求登录后强制改密）。
func defaultAdmin() (User, error) {
	salt, hash, err := hashPassword(defaultAdminPass)
	if err != nil {
		return User{}, err
	}
	return User{Name: "admin", Salt: salt, Hash: hash, Admin: true, MustChange: true}, nil
}

// ensureAccounts 保证账号文件存在且内置 admin 可用：
//   - 文件不存在：创建内置 admin 账号（默认密码 admin123，强制改密）
//   - admin 被删除：重新补建
//   - 任意账号的 salt/hash 字段被删除或清空（忘记密码时的手工重置方法）：
//     恢复为默认密码 admin123；admin 要求登录后强制改密，普通账号不强制
func ensureAccounts(path string) (created, reset bool, err error) {
	accountsPath = path
	st, statErr := loadAccounts()
	if errors.Is(statErr, os.ErrNotExist) {
		u, e := defaultAdmin()
		if e != nil {
			return false, false, e
		}
		return true, false, saveAccounts(accountStore{Users: []User{u}})
	} else if statErr != nil {
		return false, false, statErr
	}
	changed := false
	adminFound := false
	for i := range st.Users {
		u := &st.Users[i]
		if u.Salt != "" && u.Hash != "" {
			if u.Name == "admin" {
				adminFound = true
			}
			continue
		}
		salt, hash, e := hashPassword(defaultAdminPass)
		if e != nil {
			return false, false, e
		}
		u.Salt, u.Hash, u.MustChange = salt, hash, u.Admin
		reset = true
		changed = true
		if u.Name == "admin" {
			adminFound = true
		}
	}
	if !adminFound {
		u, e := defaultAdmin()
		if e != nil {
			return false, false, e
		}
		st.Users = append(st.Users, u)
		reset = true
		changed = true
	}
	if changed {
		return false, reset, saveAccounts(st)
	}
	return false, false, nil
}

func saveAccounts(st accountStore) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(accountsPath, b, 0600)
}

func loadAccounts() (accountStore, error) {
	var st accountStore
	b, err := os.ReadFile(accountsPath)
	if err != nil {
		return st, err
	}
	err = json.Unmarshal(b, &st)
	return st, err
}

func findUser(st accountStore, name string) *User {
	for i := range st.Users {
		if st.Users[i].Name == name {
			return &st.Users[i]
		}
	}
	return nil
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func setSession(w http.ResponseWriter, user string) error {
	token, err := newToken()
	if err != nil {
		return err
	}
	sessionMu.Lock()
	sessionTokens[token] = time.Now().Add(sessionTTL)
	sessionOwners[token] = user
	sessionMu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	return nil
}

func clearSession(w http.ResponseWriter, r *http.Request) {
	if c, e := r.Cookie(cookieName); e == nil {
		sessionMu.Lock()
		delete(sessionTokens, c.Value)
		delete(sessionOwners, c.Value)
		sessionMu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

// sessionUser 返回当前会话对应的账号名，未登录返回空串。
func sessionUser(r *http.Request) string {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return ""
	}
	sessionMu.Lock()
	defer sessionMu.Unlock()
	exp, ok := sessionTokens[c.Value]
	if !ok {
		return ""
	}
	if time.Now().After(exp) {
		delete(sessionTokens, c.Value)
		delete(sessionOwners, c.Value)
		return ""
	}
	return sessionOwners[c.Value]
}

// sessionOwners 记录 token 到账号名的映射（与会话表同步清理）。
var sessionOwners = map[string]string{}

func (app App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var q struct{ Name, Pass string }
	if r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "参数无效", 400)
		return
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q); err != nil || q.Name == "" {
		http.Error(w, "参数无效", 400)
		return
	}
	st, err := loadAccounts()
	if err != nil {
		http.Error(w, "账号文件不可读", 500)
		return
	}
	u := findUser(st, q.Name)
	if u == nil || !checkPassword(*u, q.Pass) {
		time.Sleep(300 * time.Millisecond) // 减缓在线爆破
		http.Error(w, "账号或密码错误", 401)
		return
	}
	if err = setSession(w, u.Name); err != nil {
		http.Error(w, "会话创建失败", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "user": u.Name, "admin": u.Admin, "mustChange": u.MustChange})
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	clearSession(w, r)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

// userMustChange 返回账号是否处于"必须改密"状态（账号不存在视为 false）。
func userMustChange(name string) bool {
	st, err := loadAccounts()
	if err != nil {
		return false
	}
	u := findUser(st, name)
	return u != nil && u.MustChange
}

// requireAuth 校验登录态；账号处于必须改密状态时仅放行
// /api/catalog、/api/password、/api/logout。
func requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := sessionUser(r)
		if user == "" {
			http.Error(w, "未登录", 401)
			return
		}
		switch r.URL.Path {
		case "/api/catalog", "/api/password", "/api/logout":
		default:
			if userMustChange(user) {
				http.Error(w, "请先修改密码", 403)
				return
			}
		}
		next(w, r)
	}
}

func requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if sessionRole(r) != "admin" {
			http.Error(w, "需要管理员权限", 403)
			return
		}
		next(w, r)
	})
}

func validPassword(pass string) bool { return len(pass) >= 6 && len(pass) <= 128 }

// 三级角色：viewer 只读 / operator 日常运维 / admin 全部权限。
// roleRank 越大权限越高。
var roleRank = map[string]int{"viewer": 1, "operator": 2, "admin": 3}

func validRole(r string) bool { _, ok := roleRank[r]; return ok }

// roleOf 计算账号的有效角色。
func roleOf(u User) string {
	if u.Admin {
		return "admin"
	}
	if validRole(u.Role) {
		return u.Role
	}
	return "operator"
}

// sessionRole 返回当前会话账号的有效角色，未登录返回空串。
func sessionRole(r *http.Request) string {
	user := sessionUser(r)
	if user == "" {
		return ""
	}
	st, err := loadAccounts()
	if err != nil {
		return ""
	}
	if u := findUser(st, user); u != nil {
		return roleOf(*u)
	}
	return ""
}

// handleAccounts：GET 列出账号（不含哈希），POST 增删账号/重置密码（仅 admin）。
func (app App) handleAccounts(w http.ResponseWriter, r *http.Request) {
	st, err := loadAccounts()
	if err != nil {
		http.Error(w, "账号文件不可读", 500)
		return
	}
	if r.Method == http.MethodGet {
		type userInfo struct {
			Name string `json:"name"`
			Role string `json:"role"`
		}
		users := make([]userInfo, 0, len(st.Users))
		for _, u := range st.Users {
			users = append(users, userInfo{Name: u.Name, Role: roleOf(u)})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"users": users})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	var q struct{ Action, Name, Pass, Role string }
	if r.Header.Get("Content-Type") != "application/json" ||
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil {
		http.Error(w, "参数无效", 400)
		return
	}
	switch q.Action {
	case "add":
		if !userPattern.MatchString(q.Name) {
			http.Error(w, "账号名需为 2-32 位字母、数字、下划线或短横线", 400)
			return
		}
		if findUser(st, q.Name) != nil {
			http.Error(w, "账号已存在", 400)
			return
		}
		if !validPassword(q.Pass) {
			http.Error(w, "密码至少 6 位", 400)
			return
		}
		salt, hash, e := hashPassword(q.Pass)
		if e != nil {
			http.Error(w, "内部错误", 500)
			return
		}
		nu := User{Name: q.Name, Salt: salt, Hash: hash}
		if q.Role != "" {
			if !validRole(q.Role) || q.Role == "admin" {
				http.Error(w, "角色无效（创建账号可选 viewer / operator）", 400)
				return
			}
			nu.Role = q.Role
		}
		st.Users = append(st.Users, nu)
	case "remove":
		if q.Name == "admin" {
			http.Error(w, "内置 admin 账号不可删除", 400)
			return
		}
		if q.Name == sessionUser(r) {
			http.Error(w, "不能删除当前登录账号", 400)
			return
		}
		kept := st.Users[:0]
		found := false
		for _, u := range st.Users {
			if u.Name == q.Name {
				found = true
				continue
			}
			kept = append(kept, u)
		}
		if !found {
			http.Error(w, "账号不存在", 400)
			return
		}
		st.Users = kept
	case "reset":
		if !validPassword(q.Pass) {
			http.Error(w, "密码至少 6 位", 400)
			return
		}
		u := findUser(st, q.Name)
		if u == nil {
			http.Error(w, "账号不存在", 400)
			return
		}
		salt, hash, e := hashPassword(q.Pass)
		if e != nil {
			http.Error(w, "内部错误", 500)
			return
		}
		u.Salt, u.Hash = salt, hash
	case "setrole":
		if !validRole(q.Role) {
			http.Error(w, "角色无效（viewer / operator / admin）", 400)
			return
		}
		if q.Name == sessionUser(r) {
			http.Error(w, "不能修改自己的角色", 400)
			return
		}
		u := findUser(st, q.Name)
		if u == nil {
			http.Error(w, "账号不存在", 400)
			return
		}
		u.Admin = q.Role == "admin"
		if u.Admin {
			u.Role = ""
		} else {
			u.Role = q.Role
		}
	default:
		http.Error(w, "未知操作", 400)
		return
	}
	if err = saveAccounts(st); err != nil {
		http.Error(w, "账号文件写入失败", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func handlePassword(w http.ResponseWriter, r *http.Request) {
	user := sessionUser(r)
	if user == "" {
		http.Error(w, "未登录", 401)
		return
	}
	var q struct{ Old, New string }
	if r.Header.Get("Content-Type") != "application/json" ||
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil {
		http.Error(w, "参数无效", 400)
		return
	}
	if !validPassword(q.New) {
		http.Error(w, "新密码至少 6 位", 400)
		return
	}
	st, err := loadAccounts()
	if err != nil {
		http.Error(w, "账号文件不可读", 500)
		return
	}
	u := findUser(st, user)
	if u == nil || !checkPassword(*u, q.Old) {
		http.Error(w, "当前密码错误", 401)
		return
	}
	salt, hash, e := hashPassword(q.New)
	if e != nil {
		http.Error(w, "内部错误", 500)
		return
	}
	u.Salt, u.Hash, u.MustChange = salt, hash, false
	if err = saveAccounts(st); err != nil {
		http.Error(w, "账号文件写入失败", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"ok": true})
}
