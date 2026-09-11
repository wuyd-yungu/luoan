package login

import (
	"encoding/json"
	"log"
	"net/http"
)

// http.go HTTP 入口（单一职责）：路由 + 参数解析 + 响应组织。
// 业务逻辑委托 auth.go，本文件不触碰存储与 JWT 实现。
// 路由：POST /login（登录）、POST /register（注册即登录），成功均返回 JWT。

// HTTP 响应码（HTTP 层自有约定，非协议枚举）
const (
	httpCodeOK  = 0 // 成功
	httpCodeErr = 1 // 失败（msg 携带原因）
)

// loginHTTPReq HTTP 登录/注册请求体
type loginHTTPReq struct {
	Account string `json:"account"`
	Pwd     string `json:"pwd"`
}

// loginHTTPResp HTTP 登录/注册响应体
type loginHTTPResp struct {
	Code     int32  `json:"code"`
	Msg      string `json:"msg"`
	PlayerID int64  `json:"player_id,omitempty"`
	Token    string `json:"token,omitempty"`
}

// ServeHTTP 实现 http.Handler：POST /login 账号密码登录、POST /register 账号注册（即登录）
func (h *LoginHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		writeJSON(w, loginHTTPResp{Code: httpCodeErr, Msg: "method not allowed"})
		return
	}
	var req loginHTTPReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, loginHTTPResp{Code: httpCodeErr, Msg: "bad request body"})
		return
	}
	if req.Account == "" || req.Pwd == "" {
		writeJSON(w, loginHTTPResp{Code: httpCodeErr, Msg: "account and pwd required"})
		return
	}

	var (
		pid int64
		tk  string
		err error
	)
	switch r.URL.Path {
	case "/login":
		pid, tk, err = h.loginByAccount(r.Context(), req.Account, req.Pwd)
	case "/register":
		pid, tk, err = h.registerByAccount(r.Context(), req.Account, req.Pwd)
	default:
		writeJSON(w, loginHTTPResp{Code: httpCodeErr, Msg: "unknown path"})
		return
	}
	if err != nil {
		log.Printf("[login] http %s failed account=%s: %v", r.URL.Path, req.Account, err)
		writeJSON(w, loginHTTPResp{Code: httpCodeErr, Msg: err.Error()})
		return
	}
	writeJSON(w, loginHTTPResp{Code: httpCodeOK, Msg: "ok", PlayerID: pid, Token: tk})
}

func writeJSON(w http.ResponseWriter, resp loginHTTPResp) {
	_ = json.NewEncoder(w).Encode(resp)
}
