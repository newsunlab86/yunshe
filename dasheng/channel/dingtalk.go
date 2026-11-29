package channel

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	dingtalkoauth2 "github.com/alibabacloud-go/dingtalk/oauth2_1_0"
	dingtalkrobot "github.com/alibabacloud-go/dingtalk/robot_1_0"
	teaUtil "github.com/alibabacloud-go/tea-utils/v2/service"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng"
	"github.com/newsunlab86/yunshe/dasheng/session"
	"github.com/newsunlab86/yunshe/dasheng/utils"
	"github.com/newsunlab86/yunshe/storage"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/chatbot"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/client"
	dingLogger "github.com/open-dingtalk/dingtalk-stream-sdk-go/logger"
	dingUtils "github.com/open-dingtalk/dingtalk-stream-sdk-go/utils"
)

const (
	receivedFilesRelativePath = "received-files"
	defaultImageExt           = ".png"
	defaultAudioExt           = ".amr"
	defaultMediaExt           = ""

	dingMediaUploadURL = "https://oapi.dingtalk.com/media/upload"
	maxFileSendSize    = 20 * 1024 * 1024
	maxImageSendSize   = 20 * 1024 * 1024
	maxVoiceSendSize   = 2 * 1024 * 1024
	maxVideoSendSize   = 10 * 1024 * 1024

	dingMediaKindImage = "image"
	dingMediaKindVoice = "voice"
	dingMediaKindVideo = "video"
	dingMediaKindFile  = "file"
)

var dingFileSendableExts = map[string]struct{}{
	"pdf":  {},
	"doc":  {},
	"docx": {},
	"xls":  {},
	"xlsx": {},
	"ppt":  {},
	"pptx": {},
	"zip":  {},
	"rar":  {},
}

var dingImageSendableExts = map[string]struct{}{
	"jpg":  {},
	"jpeg": {},
	"png":  {},
	"gif":  {},
}

var dingVoiceSendableExts = map[string]struct{}{
	"amr": {},
	"mp3": {},
	"wav": {},
}

var dingVideoSendableExts = map[string]struct{}{
	"mp4": {},
}

type dingMediaKindInfo struct {
	Kind    string
	Ext     string
	MaxSize int64
}

func dingMediaKindOf(fileName string) (dingMediaKindInfo, error) {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(fileName)), ".")
	switch {
	case inExtSet(dingImageSendableExts, ext):
		return dingMediaKindInfo{Kind: dingMediaKindImage, Ext: ext, MaxSize: maxImageSendSize}, nil
	case inExtSet(dingVoiceSendableExts, ext):
		return dingMediaKindInfo{Kind: dingMediaKindVoice, Ext: ext, MaxSize: maxVoiceSendSize}, nil
	case inExtSet(dingVideoSendableExts, ext):
		return dingMediaKindInfo{Kind: dingMediaKindVideo, Ext: ext, MaxSize: maxVideoSendSize}, nil
	case inExtSet(dingFileSendableExts, ext):
		return dingMediaKindInfo{Kind: dingMediaKindFile, Ext: ext, MaxSize: maxFileSendSize}, nil
	}
	return dingMediaKindInfo{}, fmt.Errorf("unsupported file type for dingtalk: %s", ext)
}

func inExtSet(set map[string]struct{}, key string) bool {
	_, ok := set[key]
	return ok
}

type AccessToken struct {
	AccessToken string `json:"access_token"`
	ExpiredTime int64  `json:"expired_time"`
}

var (
	DingBotClient   *client.StreamClient
	accessTokenInfo = new(AccessToken)
	accessTokenMu   sync.RWMutex
)

type MediaItem struct {
	Type    string // "image", "audio", "file"
	Content []byte
	Name    string
}

type Dingtalk struct {
	Ctx     context.Context
	Client  *client.StreamClient
	Message *chatbot.BotCallbackDataModel

	Prompt     string
	SenderNick string

	Medias []MediaItem
}

type DingResp struct {
	ErrCode int32  `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

func StartDingRobot(ctx context.Context, clientId, secretId string) {
	defer func() {
		if err := recover(); err != nil {
			logger.ErrorCtx(ctx, "ding exec panic", "err", err, "stack", string(debug.Stack()))
		}
	}()

	dingLogger.SetLogger(logger.Logger)
	tool := common.CtxGetTool(ctx).(*account.Tool)
	account := common.CtxGetAccount(ctx).(*account.Account)
	receiver := createChatReceiver(account, tool)
	DingBotClient = client.NewStreamClient(
		client.WithAppCredential(client.NewAppCredentialConfig(clientId, secretId)),
		client.WithUserAgent(client.NewDingtalkGoSDKUserAgent()),
		client.WithProxy(""), //
		client.WithSubscription(dingUtils.SubscriptionTypeKCallback, "/v1.0/im/bot/messages/get",
			chatbot.NewDefaultChatBotFrameHandler(receiver).OnEventReceived),
	)

	err := DingBotClient.Start(ctx)
	if err != nil {
		logger.ErrorCtx(ctx, "start dingbot fail", "err", err)
		return
	}

	logger.Info("DingRobot Info", "clientId", DingBotClient.AppCredential.ClientId)
}

func createChatReceiver(account *account.Account, tool *account.Tool) func(context.Context, *chatbot.BotCallbackDataModel) ([]byte, error) {
	return func(ctx context.Context, message *chatbot.BotCallbackDataModel) ([]byte, error) {
		defer func() {
			if err := recover(); err != nil {
				logger.ErrorCtx(ctx, "ding exec panic", "err", err, "stack", string(debug.Stack()))
			}
		}()
		newCxt := common.CtxWithAccount(ctx, account)
		newCxt = common.CtxWithTool(newCxt, tool)
		sess, err := session.GetSession(account, tool, DingBotClient.AppCredential.ClientId)
		if err != nil {
			logger.Error("Create chat session error.")
			return nil, err
		}
		newCxt = common.CtxWithTaskSession(newCxt, sess)
		d := NewDingtalk(newCxt, message)
		go func() {
			defer func() {
				if err := recover(); err != nil {
					logger.ErrorCtx(ctx, "ding exec panic", "err", err, "stack", string(debug.Stack()))
				}
			}()
			d.Exec()
		}()
		return nil, nil
	}
}

func NewDingtalk(ctx context.Context, message *chatbot.BotCallbackDataModel) *Dingtalk {
	d := &Dingtalk{
		Ctx:        ctx,
		Message:    message,
		Client:     DingBotClient,
		SenderNick: message.SenderNick,
	}
	d.Ctx = common.CtxWithFileSender(ctx, d)
	return d
}

func (d *Dingtalk) Exec() {
	if !d.checkValid() {
		logger.ErrorCtx(d.Ctx, "check valid fail")
		return
	}
	messageChan := &common.MsgChan{
		NormalMessageChan: make(chan *common.MsgInfo),
	}
	go d.execChannel(messageChan)

	go d.execLLM(messageChan)
}

func (d *Dingtalk) execChannel(msgChan *common.MsgChan) {
	d.sendText(msgChan)
}

func (d *Dingtalk) execLLM(msgChan *common.MsgChan) {
	defer func() {
		if err := recover(); err != nil {
			logger.ErrorCtx(d.Ctx, "GetContent panic err", "err", err, "stack", string(debug.Stack()))
		}
		if msgChan.NormalMessageChan != nil {
			close(msgChan.NormalMessageChan)
		}

		if msgChan.StrMessageChan != nil {
			close(msgChan.StrMessageChan)
		}
	}()
	if d.tryApprovalReply() {
		return
	}
	dasheng.RunDasheng(d.Ctx, d.Client.AppCredential.ClientId, d.Prompt, msgChan)
}

func (d *Dingtalk) tryApprovalReply() bool {
	var _account *account.Account
	var _tool *account.Tool
	var _sess *session.UserTask[*schema.Message]
	if acc := common.CtxGetAccount(d.Ctx); acc != nil {
		if a, ok := acc.(*account.Account); ok {
			_account = a
		}
	}
	if tool := common.CtxGetTool(d.Ctx); tool != nil {
		if t, ok := tool.(*account.Tool); ok {
			_tool = t
		}
	}
	if sess := common.CtxGetTaskSession(d.Ctx); sess != nil {
		if s, ok := sess.(*session.UserTask[*schema.Message]); ok {
			_sess = s
		}
	}

	if _account == nil || _tool == nil || _sess == nil {
		return false
	}

	var flags []interface{}
	switch strings.ToLower(d.Message.Text.Content) {
	case "y", "yes", "ok", "同意", "approve", "approved", "1", "√":
		flags = []interface{}{"approved"}
	case "n", "no", "拒绝", "reject", "rejected", "0", "X":
		flags = []interface{}{"rejected"}
	default:
		return false
	}

	return _sess.Approval(flags) == nil
}

func (d *Dingtalk) sendText(messageChan *common.MsgChan) {
	var totalMsg string
	if messageChan.NormalMessageChan != nil {
		var msg *common.MsgInfo
		for msg = range messageChan.NormalMessageChan {
			totalMsg += msg.Content
			if msg.Finished {
				d.SimpleReplyMarkdown([]byte(totalMsg))
				totalMsg = ""
			}
		}
	}
}

func (d *Dingtalk) SimpleReplyMarkdown(content []byte) (*DingResp, error) {
	requestBody := map[string]interface{}{
		"msgtype": "markdown",
		"markdown": map[string]interface{}{
			"title": "[markdown]",
			"text":  string(content),
		},
	}
	return d.ReplyMessage(requestBody)
}

func (d *Dingtalk) ReplyMessage(requestBody map[string]interface{}) (*DingResp, error) {
	requestJsonBody, _ := json.Marshal(requestBody)
	req, err := http.NewRequestWithContext(d.Ctx, http.MethodPost, d.Message.SessionWebhook, bytes.NewReader(requestJsonBody))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "*/*")

	httpClient := common.GetRobotProxyClient()

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	sendRsp := new(DingResp)
	err = json.Unmarshal(data, sendRsp)
	if err != nil {
		return nil, err
	}

	if sendRsp.ErrCode != 0 {
		return nil, errors.New(sendRsp.ErrMsg)
	}

	return sendRsp, err
}

func (d *Dingtalk) SendFile(ctx context.Context, store interface{}, remote string) error {
	storer, ok := store.(storage.Storage)
	if !ok {
		return errors.New("invalid storage type")
	}

	info, err := storer.Stat(remote)
	if err != nil {
		return err
	}

	if info.IsDir {
		return errors.New("only a single file can be sent")
	}
	if info.Size == 0 {
		return errors.New("file is empty")
	}

	displayName := path.Base(remote)

	kind, err := dingMediaKindOf(displayName)
	if err != nil {
		return fmt.Errorf("%w, supported: image(jpg,jpeg,png,gif), voice(amr,mp3,wav), video(mp4), file(pdf,doc,docx,xls,xlsx,ppt,pptx,zip,rar)", err)
	}
	if info.Size > kind.MaxSize {
		return fmt.Errorf("%s too large: %d bytes, max %d bytes", kind.Kind, info.Size, kind.MaxSize)
	}

	reader, err := storer.ReadFile(remote)
	if err != nil {
		return err
	}
	defer reader.Close()

	data, err := io.ReadAll(reader)
	if err != nil {
		return fmt.Errorf("read file failed: %w", err)
	}

	token, err := d.GetAccessToken()
	if err != nil {
		return fmt.Errorf("get access token failed: %w", err)
	}

	mediaId, err := d.UploadMedia(ctx, token, kind.Kind, displayName, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("upload media failed: %w", err)
	}

	msgKey, msgParam, err := d.buildSendMsgParam(ctx, token, kind, mediaId, displayName, data)
	if err != nil {
		return err
	}

	robotClient, err := d.CreateDingRobotClient()
	if err != nil {
		return fmt.Errorf("create robot client failed: %w", err)
	}

	headers := &dingtalkrobot.OrgGroupSendHeaders{
		XAcsDingtalkAccessToken: tea.String(token),
	}

	if d.Message.ConversationType == "2" {
		openConversationId := d.Message.ConversationId
		if openConversationId == "" {
			return errors.New("openConversationId is empty")
		}
		_, err = robotClient.OrgGroupSendWithOptions(&dingtalkrobot.OrgGroupSendRequest{
			RobotCode:          tea.String(d.RobotCode()),
			OpenConversationId: tea.String(openConversationId),
			MsgKey:             tea.String(msgKey),
			MsgParam:           tea.String(msgParam),
		}, headers, &teaUtil.RuntimeOptions{})
		if err != nil {
			return fmt.Errorf("send group file message failed: %w", err)
		}
		return nil
	}

	if d.Message.SenderStaffId == "" {
		return errors.New("senderStaffId is empty")
	}
	_, err = robotClient.BatchSendOTOWithOptions(&dingtalkrobot.BatchSendOTORequest{
		RobotCode: tea.String(d.RobotCode()),
		UserIds:   []*string{tea.String(d.Message.SenderStaffId)},
		MsgKey:    tea.String(msgKey),
		MsgParam:  tea.String(msgParam),
	}, &dingtalkrobot.BatchSendOTOHeaders{
		XAcsDingtalkAccessToken: tea.String(token),
	}, &teaUtil.RuntimeOptions{})
	if err != nil {
		return fmt.Errorf("send p2p file message failed: %w", err)
	}
	return nil
}

func (d *Dingtalk) RobotCode() string {
	toolInterface := common.CtxGetTool(d.Ctx)
	if toolInterface == nil {
		return ""
	}
	tool, ok := toolInterface.(*account.Tool)
	if !ok {
		return ""
	}
	if v, ok := tool.Parameters["robot_client_id"].(string); ok {
		return v
	}
	return ""
}

func (d *Dingtalk) buildSendMsgParam(ctx context.Context, accessToken string, kind dingMediaKindInfo, mediaId, displayName string, data []byte) (string, string, error) {
	switch kind.Kind {
	case dingMediaKindImage:
		msgParam, err := json.Marshal(map[string]string{"photoURL": mediaId})
		if err != nil {
			return "", "", err
		}
		return "sampleImageMsg", string(msgParam), nil
	case dingMediaKindVoice:
		msgParam, err := json.Marshal(map[string]any{
			"mediaId":  mediaId,
			"duration": mediaDurationSeconds(kind.Ext, data),
		})
		if err != nil {
			return "", "", err
		}
		return "sampleAudio", string(msgParam), nil
	case dingMediaKindVideo:
		picMediaId, err := d.uploadVideoCover(ctx, accessToken)
		if err != nil {
			return "", "", fmt.Errorf("upload video cover failed: %w", err)
		}
		msgParam, err := json.Marshal(map[string]any{
			"videoMediaId": mediaId,
			"videoType":    kind.Ext,
			"duration":     mediaDurationSeconds(kind.Ext, data),
			"picMediaId":   picMediaId,
		})
		if err != nil {
			return "", "", err
		}
		return "sampleVideo", string(msgParam), nil
	default:
		msgParam, err := json.Marshal(map[string]string{
			"mediaId":  mediaId,
			"fileName": displayName,
			"fileType": kind.Ext,
		})
		if err != nil {
			return "", "", err
		}
		return "sampleFile", string(msgParam), nil
	}
}

func (d *Dingtalk) uploadVideoCover(ctx context.Context, accessToken string) (string, error) {
	cover, err := buildSolidCoverPNG(200, 150)
	if err != nil {
		return "", err
	}
	return d.UploadMedia(ctx, accessToken, dingMediaKindImage, "cover.png", bytes.NewReader(cover))
}

func buildSolidCoverPNG(width, height int) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	pix := img.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = 0x1f, 0x2a, 0x37, 0xff
	}
	buf := &bytes.Buffer{}
	if err := png.Encode(buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func mediaDurationSeconds(ext string, data []byte) int {
	var seconds float64
	switch ext {
	case "amr":
		seconds = amrDurationSeconds(data)
	case "mp3":
		seconds = mp3DurationSeconds(data)
	case "wav":
		seconds = wavDurationSeconds(data)
	case "mp4":
		seconds = mp4DurationSeconds(data)
	}
	if seconds <= 0 {
		return 1
	}
	d := int(seconds)
	if seconds > float64(d) {
		d++
	}
	if d < 1 {
		d = 1
	}
	return d
}

func amrDurationSeconds(data []byte) float64 {
	frameSizes := []int{12, 13, 15, 17, 19, 20, 26, 31, 5, 6, 5, 5, 0, 0, 0, 0}
	var p int
	switch {
	case bytes.HasPrefix(data, []byte("#!AMR\n")):
		p = 6
	case bytes.HasPrefix(data, []byte("#!AMR-WB\n")):
		p = 9
	default:
		return 0
	}
	frames := 0
	for p < len(data) {
		size := frameSizes[int(data[p]>>3)&0x0F]
		if size <= 0 {
			break
		}
		p += 1 + size
		frames++
	}
	if p < len(data) {
		frames++
	}
	return float64(frames) * 0.02
}

func mp3DurationSeconds(data []byte) float64 {
	for i := 0; i+4 <= len(data) && i < 4096; i++ {
		if data[i] != 0xFF || data[i+1]&0xE0 != 0xE0 {
			continue
		}
		version := (data[i+1] >> 3) & 0x03
		layer := (data[i+1] >> 1) & 0x03
		brIdx := int(data[i+2] >> 4)
		if layer != 1 || brIdx == 0 || brIdx == 15 {
			continue
		}
		var br int
		if version == 3 {
			br = []int{32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}[brIdx-1]
		} else {
			br = []int{8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}[brIdx-1]
		}
		return float64(len(data)) * 8 / (float64(br) * 1000)
	}
	return 0
}

func wavDurationSeconds(data []byte) float64 {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return 0
	}
	var byteRate, dataSize uint32
	for i := 12; i+8 <= len(data); {
		id := string(data[i : i+4])
		size := int(binary.LittleEndian.Uint32(data[i+4 : i+8]))
		if id == "fmt " && i+20 <= len(data) {
			byteRate = binary.LittleEndian.Uint32(data[i+16 : i+20])
		} else if id == "data" {
			if i+8+size > len(data) {
				dataSize = uint32(len(data) - i - 8)
			} else {
				dataSize = uint32(size)
			}
			break
		}
		if size <= 0 {
			break
		}
		i += 8 + size
	}
	if byteRate == 0 {
		return 0
	}
	return float64(dataSize) / float64(byteRate)
}

func mp4DurationSeconds(data []byte) float64 {
	idx := bytes.Index(data, []byte("mvhd"))
	if idx < 0 || idx+4 > len(data) {
		return 0
	}
	p := idx + 4
	version := data[p]
	p += 4
	if version == 1 {
		if p+28 > len(data) {
			return 0
		}
		timescale := binary.BigEndian.Uint32(data[p+16 : p+20])
		duration := binary.BigEndian.Uint64(data[p+20 : p+28])
		if timescale == 0 {
			return 0
		}
		return float64(duration) / float64(timescale)
	}
	if p+16 > len(data) {
		return 0
	}
	timescale := binary.BigEndian.Uint32(data[p+8 : p+12])
	duration := binary.BigEndian.Uint32(data[p+12 : p+16])
	if timescale == 0 {
		return 0
	}
	return float64(duration) / float64(timescale)
}

func (d *Dingtalk) UploadMedia(ctx context.Context, accessToken, uploadType, fileName string, reader io.Reader) (string, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	part, err := writer.CreateFormFile("media", fileName)
	if err != nil {
		return "", err
	}
	if _, err = io.Copy(part, reader); err != nil {
		return "", err
	}
	if err = writer.Close(); err != nil {
		return "", err
	}

	reqURL := fmt.Sprintf("%s?access_token=%s&type=%s", dingMediaUploadURL, url.QueryEscape(accessToken), url.QueryEscape(uploadType))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	httpClient := common.GetRobotProxyClient()
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respData, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var uploadResp struct {
		ErrCode int32  `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
		MediaId string `json:"media_id"`
	}
	if err := json.Unmarshal(respData, &uploadResp); err != nil {
		return "", fmt.Errorf("unmarshal upload response failed: %w, body: %s", err, string(respData))
	}
	if uploadResp.ErrCode != 0 {
		return "", fmt.Errorf("upload media failed: %s (code %d)", uploadResp.ErrMsg, uploadResp.ErrCode)
	}
	if uploadResp.MediaId == "" {
		return "", errors.New("upload media failed: empty media_id")
	}

	return uploadResp.MediaId, nil
}

func (d *Dingtalk) CreateDingAuthClient() (_result *dingtalkoauth2.Client, _err error) {
	config := &openapi.Config{}
	config.Protocol = tea.String("https")
	config.RegionId = tea.String("central")
	_result = &dingtalkoauth2.Client{}
	_result, _err = dingtalkoauth2.NewClient(config)
	return _result, _err
}

func (d *Dingtalk) CreateDingRobotClient() (result *dingtalkrobot.Client, err error) {
	config := &openapi.Config{}
	config.Protocol = tea.String("https")
	config.RegionId = tea.String("central")
	result = &dingtalkrobot.Client{}
	result, err = dingtalkrobot.NewClient(config)
	return result, err
}

func (d *Dingtalk) GetAccessToken() (string, error) {
	toolInterface := common.CtxGetTool(d.Ctx)
	if toolInterface == nil {
		return "", errors.New("tool is nil")
	}
	tool, ok := toolInterface.(*account.Tool)
	if !ok {
		return "", errors.New("invalid tool type")
	}

	clientId, ok := tool.Parameters["robot_client_id"].(string)
	if !ok {
		return "", errors.New("robot_client_id is invalid")
	}
	secretId, ok := tool.Parameters["robot_secret_id"].(string)
	if !ok {
		return "", errors.New("robot_secret_id is invalid")
	}

	getTokenRequest := &dingtalkoauth2.GetTokenRequest{
		ClientId:     tea.String(clientId),
		ClientSecret: tea.String(secretId),
		GrantType:    tea.String("client_credentials"),
	}

	authClient, err := d.CreateDingAuthClient()
	if err != nil {
		return "", err
	}

	resp, err := authClient.GetToken(tea.String(d.Message.ChatbotCorpId), getTokenRequest)
	if err != nil {
		return "", err
	}

	accessTokenMu.Lock()
	accessTokenInfo.AccessToken = tea.StringValue(resp.Body.AccessToken)
	accessTokenInfo.ExpiredTime = time.Now().Unix() + int64(tea.Int32Value(resp.Body.ExpiresIn)) - 300
	token := accessTokenInfo.AccessToken
	accessTokenMu.Unlock()
	return token, nil
}

func (d *Dingtalk) checkValid() bool {
	accessToken, err := d.GetAccessToken()
	if err != nil {
		logger.ErrorCtx(d.Ctx, "get access token error", "err", err)
		return false
	}

	// group need to at bot
	atBot, err := d.GetMessageContent(accessToken)
	if err != nil {
		logger.ErrorCtx(d.Ctx, "get message content error", "err", err)
		d.SimpleReplyMarkdown([]byte(err.Error()))
		return false
	}
	if d.Message.ConversationType == "2" {
		if !atBot {
			logger.WarnCtx(d.Ctx, "no at bot")
			return false
		}
	}

	return true
}

func (d *Dingtalk) GetMessageContent(accessToken string) (bool, error) {
	if d.Message == nil {
		return false, errors.New("callback data is nil")
	}

	botAt := false
	content := d.Message.Text.Content

	switch d.Message.Msgtype {
	case "richText":
		richContent, err := d.handleRichText(accessToken)
		if err != nil {
			logger.ErrorCtx(d.Ctx, "handle richText error", "err", err)
			d.SimpleReplyMarkdown([]byte(err.Error()))
			return false, err
		}
		if content != "" && richContent != "" {
			content = content + "\n" + richContent
		} else if richContent != "" {
			content = richContent
		}
	case "picture", "audio", "file":
		mediaContent, err := d.handleSingleMedia(accessToken)
		if err != nil {
			d.SimpleReplyMarkdown([]byte(err.Error()))
			return false, err
		}
		if content != "" && mediaContent != "" {
			content = content + "\n" + mediaContent
		} else if mediaContent != "" {
			content = mediaContent
		}
	}

	d.Prompt = content
	for _, atID := range d.Message.AtUsers {
		if atID.DingtalkId == d.Message.ChatbotUserId {
			botAt = true
			break
		}
	}

	return botAt, nil
}

func (d *Dingtalk) handleRichText(accessToken string) (string, error) {
	cMap, ok := d.Message.Content.(map[string]interface{})
	if !ok {
		return "", errors.New("richText content format invalid")
	}

	richTextList, ok := cMap["richText"].([]interface{})
	if !ok {
		return "", errors.New("richText array not found")
	}

	var textParts []string
	for _, item := range richTextList {
		itemMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}

		if txt, ok := itemMap["text"].(string); ok && txt != "" {
			textParts = append(textParts, txt)
		}

		if _, hasCode := itemMap["downloadCode"].(string); hasCode {
			imageData, imageName, err := d.GetMediaContent(accessToken, itemMap, "image")
			if err != nil {
				logger.WarnCtx(d.Ctx, "get image from richText fail", "err", err)
			} else {
				d.Medias = append(d.Medias, MediaItem{
					Type:    "image",
					Content: imageData,
					Name:    imageName,
				})
			}
		}
	}

	saveContent, err := d.saveReceivedMedia()
	if err != nil {
		return "", err
	}

	content := strings.Join(textParts, saveContent)
	return content, nil
}

func (d *Dingtalk) handleSingleMedia(accessToken string) (string, error) {
	c, ok := d.Message.Content.(map[string]interface{})
	if !ok {
		return "", nil
	}

	switch d.Message.Msgtype {
	case "picture":
		imageData, imageName, err := d.GetMediaContent(accessToken, c, "image")
		if err != nil {
			return "", fmt.Errorf("get image content fail: %w", err)
		}
		media := MediaItem{Type: "image", Content: imageData, Name: imageName}
		d.Medias = append(d.Medias, media)

		content, err := d.saveReceivedMedia()
		if err != nil {
			return "", fmt.Errorf("save received images fail: %w", err)
		}
		return content, nil

	case "audio":
		audioData, audioName, err := d.GetMediaContent(accessToken, c, "audio")
		if err != nil {
			return "", fmt.Errorf("get audio content fail: %w", err)
		}
		media := MediaItem{Type: "audio", Content: audioData, Name: audioName}
		d.Medias = append(d.Medias, media)

		content, err := d.saveReceivedMedia()
		if err != nil {
			return "", fmt.Errorf("save received audio fail: %w", err)
		}
		return content, nil

	case "file":
		fileData, fileName, err := d.GetMediaContent(accessToken, c, "file")
		if err != nil {
			return "", fmt.Errorf("get file content fail: %w", err)
		}
		media := MediaItem{Type: "file", Content: fileData, Name: fileName}
		d.Medias = append(d.Medias, media)

		content, err := d.saveReceivedMedia()
		if err != nil {
			return "", fmt.Errorf("save received file fail: %w", err)
		}
		return content, nil

	default:
		return "", nil
	}
}

func (d *Dingtalk) downloadFileByCode(accessToken, downloadCode string) ([]byte, error) {
	toolInterface := common.CtxGetTool(d.Ctx)
	if toolInterface == nil {
		return nil, errors.New("tool is nil")
	}
	tool, ok := toolInterface.(*account.Tool)
	if !ok {
		return nil, errors.New("invalid tool type")
	}

	robotClientId, ok := tool.Parameters["robot_client_id"].(string)
	if !ok {
		return nil, errors.New("robot_client_id is invalid")
	}

	dingClient, err := d.CreateDingRobotClient()
	if err != nil {
		logger.ErrorCtx(d.Ctx, "create ding client failed", "err", err)
		return nil, err
	}

	robotMessageFileDownloadRequest := &dingtalkrobot.RobotMessageFileDownloadRequest{
		DownloadCode: tea.String(downloadCode),
		RobotCode:    tea.String(robotClientId),
	}

	resp, err := dingClient.RobotMessageFileDownloadWithOptions(robotMessageFileDownloadRequest, &dingtalkrobot.RobotMessageFileDownloadHeaders{
		XAcsDingtalkAccessToken: tea.String(accessToken),
	}, &teaUtil.RuntimeOptions{})
	if err != nil {
		logger.ErrorCtx(d.Ctx, "download file failed", "err", err)
		return nil, err
	}

	data, err := common.DownloadFile(tea.StringValue(resp.Body.DownloadUrl))
	if err != nil {
		logger.ErrorCtx(d.Ctx, "download file failed", "err", err)
		return nil, err
	}

	return data, nil
}

func generateMediaFileName(mediaType, baseName, ext string) string {
	timestamp := time.Now().Format("20060102_150405")

	if baseName != "" {
		switch mediaType {
		case "image":
			return "image_" + baseName + ext
		case "audio":
			return "audio_" + baseName + ext
		case "file":
			return "file_" + baseName + ext
		default:
			return "media_" + baseName + ext
		}
	}

	switch mediaType {
	case "image":
		return "image_" + timestamp + ext
	case "audio":
		return "audio_" + timestamp + ext
	case "file":
		return "file_" + timestamp + ext
	default:
		return "media_" + timestamp + ext
	}
}

func contentString(c map[string]interface{}, key string) string {
	v, ok := c[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(v)
}

func sanitizeFileName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(strings.TrimSpace(name))
	if name == "." || name == ".." || name == "/" {
		return ""
	}
	return name
}

func defaultExtForMediaType(mediaType string) string {
	switch mediaType {
	case "image":
		return defaultImageExt
	case "audio":
		return defaultAudioExt
	default:
		return defaultMediaExt
	}
}

func resolveMediaExt(mediaType, originalName string, data []byte) string {
	if ext := filepath.Ext(originalName); ext != "" {
		return strings.ToLower(ext)
	}

	if ext := detectExtByContent(data); ext != "" {
		return ext
	}

	return defaultExtForMediaType(mediaType)
}

func detectExtByContent(data []byte) string {
	if len(data) == 0 {
		return ""
	}

	contentType := http.DetectContentType(data)
	if idx := strings.Index(contentType, ";"); idx >= 0 {
		contentType = strings.TrimSpace(contentType[:idx])
	}

	switch contentType {
	case "application/pdf":
		return ".pdf"
	case "application/zip":
		return ".zip"
	case "application/gzip":
		return ".gz"
	case "text/plain":
		return ".txt"
	case "text/html":
		return ".html"
	case "text/xml", "application/xml":
		return ".xml"
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/bmp":
		return ".bmp"
	case "audio/mpeg":
		return ".mp3"
	case "audio/wav", "audio/wave", "audio/x-wav":
		return ".wav"
	case "audio/mp4", "audio/m4a":
		return ".m4a"
	case "video/mp4":
		return ".mp4"
	default:
		return ""
	}
}

func (d *Dingtalk) GetMediaContent(accessToken string, c map[string]interface{}, mediaType string) ([]byte, string, error) {
	dc, ok := c["downloadCode"].(string)
	if !ok {
		return nil, "", errors.New("download code not exist")
	}

	originalName := sanitizeFileName(contentString(c, "fileName"))

	data, err := d.downloadFileByCode(accessToken, dc)
	if err != nil {
		return nil, generateMediaFileName(mediaType, "", defaultExtForMediaType(mediaType)), err
	}

	ext := resolveMediaExt(mediaType, originalName, data)
	baseName := strings.TrimSuffix(originalName, filepath.Ext(originalName))

	return data, generateMediaFileName(mediaType, baseName, ext), nil
}

func (d *Dingtalk) saveReceivedMedia() (string, error) {
	if len(d.Medias) == 0 {
		return "", errors.New("no media content to save")
	}

	taskDir, ok := utils.TaskRootPath(d.Ctx)
	if !ok {
		return "", errors.New("get task directory failed")
	}

	receivedFilesDir := filepath.Join(taskDir, receivedFilesRelativePath)

	err := os.MkdirAll(receivedFilesDir, 0755)
	if err != nil {
		logger.ErrorCtx(d.Ctx, "create received files directory failed", "err", err, "dir", receivedFilesDir)
		return "", err
	}

	saveMsg := ""
	for _, media := range d.Medias {
		if len(media.Content) == 0 {
			continue
		}
		fileName := sanitizeFileName(media.Name)
		if fileName == "" {
			fileName = generateMediaFileName(media.Type, "", resolveMediaExt(media.Type, "", media.Content))
		}
		if filepath.Ext(fileName) == "" {
			fileName += resolveMediaExt(media.Type, fileName, media.Content)
		}
		filePath := filepath.Join(receivedFilesDir, fileName)

		err = os.WriteFile(filePath, media.Content, 0644)
		if err != nil {
			logger.ErrorCtx(d.Ctx, "save "+media.Type+" failed", "err", err, "path", filePath)
			return "", err
		}
		saveMsg += fmt.Sprintf("Received file successfully: %s\n", fileName)
	}
	saveMsg += "All files saved to: " + receivedFilesRelativePath

	d.Medias = nil

	return saveMsg, nil
}
