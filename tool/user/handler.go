package user

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/smtp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jordan-wright/email"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
)

type Handler struct {
	config *common.AccountConfig
}

var _userHandlerInstance *Handler = nil

func NewHandler(config *common.AccountConfig) *Handler {
	if _userHandlerInstance == nil {
		_userHandlerInstance = &Handler{
			config: config,
		}
	}
	return _userHandlerInstance
}

func (p *Handler) HandleUser(r chi.Router) {
	r.Post("/register", p.Register)
	r.Get("/get-account", p.GetAccount)
	r.Post("/login", p.Login)
	r.Post("/logout", p.Logout)
	r.Post("/update-user", p.UpdateUserInfo)
	r.Post("/send-verification-code", p.SendVerifyCode)
	r.Post("/change-pwd", p.ChangePwd)
}

type RegisterReq struct {
	UserID   string `json:"userId"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

type LoginReq struct {
	UserID   string `json:"userId,omitempty"`
	Password string `json:"password,omitempty"`
	Code     string `json:"code,omitempty"`
}

type UpdateUserReq struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
}

type SendCodeReq struct {
	Target string `json:"target,omitempty"`
	Type   string `json:"type,omitempty"`
}

type ChangePwdReq struct {
	OldPassword string `json:"oldPassword,omitempty"`
	NewPassword string `json:"newPassword,omitempty"`
}

type Response struct {
	Status  string      `json:"status"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

func sendJSON(w http.ResponseWriter, code int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(data)
}

func getBearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(auth[7:])
}

func (p *Handler) map2String(value any) string {
	dataType, _ := json.Marshal(value)
	dataString := string(dataType)
	return dataString
}

func (p *Handler) GetAccount(w http.ResponseWriter, r *http.Request) {
	token := getBearerToken(r)
	if token == "" {
		sendJSON(w, http.StatusUnauthorized, Response{Status: "error", Message: "Unauthorized Access."})
		return
	}

	user := account.Instance().GetAccount(token)
	if user == nil {
		sendJSON(w, http.StatusNotFound, Response{Status: "error", Message: "Cannot find account."})
		return
	}

	webdavConfig := user.Fields.Properties.Webdav
	webdavConfig.Password = ""

	providersCopy := make([]account.Provider, len(user.Fields.Properties.Providers))
	for i, provider := range user.Fields.Properties.Providers {
		providersCopy[i] = provider
		providersCopy[i].Password = ""
		providersCopy[i].Parameters = make(map[string]interface{})
		for k, v := range provider.Parameters {
			providersCopy[i].Parameters[k] = v
		}
	}

	toolsCopy := make([]account.Tool, len(user.Fields.Properties.Tools))
	for i, tool := range user.Fields.Properties.Tools {
		toolsCopy[i] = tool
		toolsCopy[i].Parameters = make(map[string]interface{})
		for k, v := range tool.Parameters {
			if k == "password" || k == "pass" {
				toolsCopy[i].Parameters[k] = ""
			} else {
				toolsCopy[i].Parameters[k] = v
			}
		}
	}

	sendJSON(w, http.StatusOK, Response{
		Status:  "ok",
		Message: "",
		Data: map[string]interface{}{
			"id":          user.Fields.ID,
			"owner":       user.Fields.Owner,
			"name":        user.Fields.UserId,
			"password":    "",
			"DisplayName": user.Fields.DisplayName,
			"email":       user.Fields.Email,
			"phone":       user.Fields.Phone,
			"avatar":      user.Fields.Avatar,
			"updateTime":  user.Fields.UpdateTime,
			"createTime":  user.Fields.CreateTime,
			"properties": map[string]string{
				"config":    p.map2String(user.Fields.Properties.Config),
				"providers": p.map2String(providersCopy),
				"tools":     p.map2String(toolsCopy),
				"webdav":    p.map2String(webdavConfig),
			},
		},
	})
}

func (p *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: "Parameter error."})
		return
	}

	if req.UserID == "" || req.Password == "" || req.Code == "" {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: "Parameter error."})
		return
	}
	if len(req.Password) < 6 {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: "Password length must be at least 6 characters."})
		return
	}

	code, err := account.VerifyCode(req.UserID, req.Code)
	if err != nil {
		sendJSON(w, http.StatusInternalServerError, Response{Status: "error", Message: "Verify code error."})
		return
	}
	if code == nil {
		sendJSON(w, http.StatusUnauthorized, Response{Status: "error", Message: "Verify code expired."})
		return
	}

	IDType := account.CheckIDType(req.UserID)
	if IDType == "unknown" {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: "Parameter error."})
		return
	}

	newAccount := account.Instance().NewAccount()
	newAccount.Fields.DisplayName = ""
	newAccount.Fields.Avatar = ""
	newAccount.Fields.Owner = "newsun"
	newAccount.Fields.UserId = account.GenerateUsername(req.UserID)
	newAccount.Fields.Password = req.Password

	switch IDType {
	case account.PreIndexEmail:
		newAccount.Fields.Email = req.UserID
	case account.PreIndexPhone:
		newAccount.Fields.Phone = req.UserID
	default:
		newAccount.Fields.UserId = req.UserID
	}

	if err := newAccount.Save(); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: err.Error()})
		return
	}

	sendJSON(w, http.StatusOK, Response{Status: "ok", Message: "Register success"})
}

func (p *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: "Parameter error."})
		return
	}

	var userID string
	var ok bool
	var err error

	if req.UserID == "" {
		sendJSON(w, http.StatusInternalServerError, Response{Status: "error", Message: "Parameter error."})
		return
	}
	if req.Password == "" && req.Code == "" {
		sendJSON(w, http.StatusInternalServerError, Response{Status: "error", Message: "Parameter error."})
		return
	}

	if req.Password != "" {
		ok, err = account.Instance().CheckPassword(req.UserID, req.Password)
		userID = req.UserID
	} else if req.Code != "" {
		code, err := account.VerifyCode(req.UserID, req.Code)
		if err != nil {
			sendJSON(w, http.StatusInternalServerError, Response{Status: "error", Message: "Verify code error."})
			return
		}
		if code == nil {
			sendJSON(w, http.StatusUnauthorized, Response{Status: "error", Message: "Verify code expired."})
			return
		}
		user := account.Instance().GetAccountByUserId(req.UserID)
		if user == nil {
			sendJSON(w, http.StatusNotFound, Response{Status: "error", Message: "user not found."})
			return
		}
		userID = user.Fields.UserId
		ok = true
	}

	if !ok || userID == "" {
		sendJSON(w, http.StatusUnauthorized, Response{Status: "error", Message: "Login failed."})
		return
	}

	session, err := account.CreateSession(userID, []string{}, int(p.config.Timeout))
	if err != nil {
		sendJSON(w, http.StatusInternalServerError, Response{Status: "error", Message: "Create session failed."})
		return
	}

	sendJSON(w, http.StatusOK, Response{
		Status:  "ok",
		Message: "Login success.",
		Data:    session,
	})
}

func (p *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	token := getBearerToken(r)
	if token == "" {
		sendJSON(w, http.StatusUnauthorized, Response{Status: "error", Message: "Unauthorized Access."})
		return
	}
	account.DeleteSession(token)
	sendJSON(w, http.StatusOK, Response{Status: "ok", Message: "Logout success."})
}

func (p *Handler) UpdateUserInfo(w http.ResponseWriter, r *http.Request) {
	token := getBearerToken(r)
	if token == "" {
		sendJSON(w, http.StatusUnauthorized, Response{Status: "error", Message: "Unauthorized Access."})
		return
	}
	_account := account.Instance().GetAccount(token)
	if _account == nil {
		sendJSON(w, http.StatusNotFound, Response{Status: "error", Message: "Cannot find account."})
		return
	}

	req := map[string]interface{}{}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: "parameter error"})
		return
	}

	displayName, ok := req["DisplayName"].(string)
	if ok {
		_account.Fields.DisplayName = displayName
	}
	avatar, ok := req["Avatar"].(string)
	if ok {
		_account.Fields.Avatar = avatar
	}
	email, ok := req["email"].(string)
	if ok {
		_account.Fields.Email = email
	}
	phone, ok := req["phone"].(string)
	if ok {
		_account.Fields.Phone = phone
	}

	properties := req["properties"].(map[string]interface{})
	config := properties["config"].(string)
	if err := json.Unmarshal([]byte(config), &_account.Fields.Properties.Config); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: err.Error()})
		return
	}

	newProviders := []account.Provider{}
	providers := properties["providers"].(string)
	if err := json.Unmarshal([]byte(providers), &newProviders); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: err.Error()})
		return
	}

	for i := range newProviders {
		accountProvider := _account.GetProvide(newProviders[i].ID)
		if accountProvider == nil {
			continue
		}
		if newProviders[i].Name == "" {
			newProviders[i].Name = accountProvider.Name
		}
		if newProviders[i].Url == "" {
			newProviders[i].Url = accountProvider.Url
		}
		if newProviders[i].User == "" {
			newProviders[i].User = accountProvider.User
		}
		if newProviders[i].Password == "" {
			newProviders[i].Password = accountProvider.Password
		}
		for key, value := range newProviders[i].Parameters {
			if (key == "password" || key == "pass") && value == "" {
				newProviders[i].Parameters[key] = accountProvider.Parameters[key]
			}
		}
	}
	_account.Fields.Properties.Providers = newProviders

	tools := properties["tools"].(string)
	newTools := []account.Tool{}
	if err := json.Unmarshal([]byte(tools), &newTools); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: err.Error()})
		return
	}

	for i := range newTools {
		accountTool := _account.GetTool(newTools[i].Name)
		if accountTool == nil {
			continue
		}

		for key, value := range newTools[i].Parameters {
			// password is empty, keep original password
			// default yunshe file tool, keep original parameters
			if ((key == "password" || key == "pass") && value == "") || newTools[i].Name == account.GetYunsheFileToolID() {
				newTools[i].Parameters[key] = accountTool.Parameters[key]
			}
		}
	}
	_account.Fields.Properties.Tools = newTools

	webdav := properties["webdav"].(string)
	orgWebdav := _account.Fields.Properties.Webdav
	if err := json.Unmarshal([]byte(webdav), &_account.Fields.Properties.Webdav); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: err.Error()})
		return
	}
	if _account.Fields.Properties.Webdav.Password == "" {
		_account.Fields.Properties.Webdav.Password = orgWebdav.Password
	}

	if err := _account.Save(); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: err.Error()})
		return
	}

	common.ProxyPool().CloseAll()

	sendJSON(w, http.StatusOK, Response{Status: "ok", Message: "Update success."})
}

func (p *Handler) SendVerifyCode(w http.ResponseWriter, r *http.Request) {
	var req SendCodeReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: "Parameter error."})
		return
	}

	if req.Target == "" {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: "Please provide Email or Phone."})
		return
	}

	vcode, err := account.StoreVerifyCode(req.Target, req.Type)
	if err != nil {
		sendJSON(w, http.StatusInternalServerError, Response{Status: "error", Message: "Store verify code failed."})
		return
	}

	userType := account.CheckIDType(req.Target)
	if userType == account.PreIndexEmail {
		if p.config.Emailvcode == "" {
			sendJSON(w, http.StatusInternalServerError, Response{Status: "error", Message: "Email verification code not configured."})
			return
		}
		err = p.sendVerifyCodeEmail(req.Target, vcode.Code, req.Type)
		if err != nil {
			sendJSON(w, http.StatusInternalServerError, Response{Status: "error", Message: "Failed to send verification code: " + err.Error()})
			return
		}
	} else {
		sendJSON(w, http.StatusNotImplemented, Response{Status: "error", Message: "Phone verification not implemented yet."})
		return
	}

	sendJSON(w, http.StatusOK, Response{
		Status:  "ok",
		Message: "Verify code sent.",
		//Data:    vcode.Code,
	})
}

func (p *Handler) sendVerifyCodeEmail(toEmail, code, codeType string) error {
	if p.config.Emailvcode == "" {
		return errors.New("Email verification code not configured.")
	}
	// p.config.Emailvcode: noreply@example.com:your-password@smtp.example.com:465

	atIdx := strings.LastIndex(p.config.Emailvcode, "@")
	if atIdx == -1 {
		return errors.New("Invalid email verification code configuration.")
	}

	colonIdx := strings.LastIndex(p.config.Emailvcode[:atIdx], ":")
	if colonIdx == -1 {
		return errors.New("Invalid email verification code configuration.")
	}

	smtpUser := p.config.Emailvcode[:colonIdx]
	smtpPass := p.config.Emailvcode[colonIdx+1 : atIdx]

	smtpServerPart := p.config.Emailvcode[atIdx+1:]
	colonIdx2 := strings.LastIndex(smtpServerPart, ":")
	smtpPort := 465
	smtpHost := smtpServerPart
	if colonIdx2 >= 0 {
		smtpHost = smtpServerPart[:colonIdx2]
		portStr := smtpServerPart[colonIdx2+1:]
		if p, err := strconv.Atoi(portStr); err == nil {
			smtpPort = p
		}
	}

	fromEmail := smtpUser

	subject := "Your Verification Code"
	switch codeType {
	case "login":
		subject = "Your Login Verification Code"
	case "register":
		subject = "Your Registration Verification Code"
	case "reset_pwd":
		subject = "Your Password Reset Verification Code"
	}

	htmlBody := fmt.Sprintf(`
		<html>
		<body>
			<h2>Verification Code</h2>
			<p>Your verification code is: <strong style="font-size: 24px; color: #007bff;">%s</strong></p>
			<p>This code will expire in 5 minutes.</p>
			<p>If you did not request this code, please ignore this email.</p>
		</body>
		</html>
	`, code)

	e := email.NewEmail()
	e.From = fromEmail
	e.To = []string{toEmail}
	e.Subject = subject
	e.HTML = []byte(htmlBody)

	smtpAddr := fmt.Sprintf("%s:%d", smtpHost, smtpPort)
	auth := smtp.PlainAuth("", smtpUser, smtpPass, smtpHost)

	return e.SendWithTLS(smtpAddr, auth, &tls.Config{ServerName: smtpHost})
}

func (p *Handler) ChangePwd(w http.ResponseWriter, r *http.Request) {
	var req ChangePwdReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: "Parameter error."})
		return
	}

	if req.NewPassword == "" || req.OldPassword == "" {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: "Please provide Email or Phone."})
		return
	}

	token := getBearerToken(r)
	if token == "" {
		sendJSON(w, http.StatusUnauthorized, Response{Status: "error", Message: "Unauthorized Access."})
		return
	}
	_account := account.Instance().GetAccount(token)
	if _account == nil {
		sendJSON(w, http.StatusNotFound, Response{Status: "error", Message: "Cannot find account."})
		return
	}

	if _account.Fields.Password != req.OldPassword {
		sendJSON(w, http.StatusUnauthorized, Response{Status: "error", Message: "Unauthorized Access."})
		return
	}

	_account.Fields.Password = req.NewPassword
	if err := _account.Save(); err != nil {
		sendJSON(w, http.StatusBadRequest, Response{Status: "error", Message: err.Error()})
		return
	}

	sendJSON(w, http.StatusOK, Response{Status: "ok", Message: "Update success."})
}
