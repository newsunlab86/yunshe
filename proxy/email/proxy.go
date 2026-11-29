package email

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	"github.com/jordan-wright/email"

	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
)

type EmailClient interface {
	FetchEmails(req FetchEmailsRequest) ([]EmailMessage, int64, error)
	SearchEmails(req SearchEmailsRequest) ([]EmailMessage, error)
	SendEmail(remote string, htmlBody []byte, req SendEmailRequest) error
	SaveToDrafts(remote string, htmlBody []byte, req SendEmailRequest) error
	ListAttachment(req FetchEmailsRequest) ([]*EmailMessage, error)
	GetAttachment(uid uint32, folder, fileName string, readBody bool) (*EmailAttachment, []byte, error)
	MarkEmails(req common.MarkRequest) error
	MoveEmail(req common.MoveFileRequest) error
	CopyEmail(req common.MoveFileRequest) error
	DeleteEmails(folder string, uids []uint32) error
	ListFolders() ([]EmailMessage, error)
	CreateFolder(name string) error
	RemoveFolder(name string) error
	Close() error
}

type IMAPClient struct {
	imapClient *client.Client
	config     *EmailServerConfig
	lastUsed   time.Time
	createdAt  time.Time
}

func NewEmailClient(c context.Context, fs string) (EmailClient, error) {
	accessCode := ""
	if auth := common.CtxGetAuth(c); auth != nil {
		accessCode = auth.(string)
	}
	if accessCode == "" {
		log.Printf("Invalid access code")
		return nil, errors.New("Invalid access code")
	}
	account := account.Instance().GetAccount(accessCode)
	fs = strings.TrimSuffix(fs, ":")
	emailcfg := account.GetTool(fs)

	client, err := common.ProxyPool().GetConnection(fs, func() (common.ProxyConnection, error) {
		return newIMAPClient(account, emailcfg)
	})
	if err != nil {
		return nil, err
	}
	return client.(*IMAPClient), nil
}

func NewEmailClientAgent(ctx context.Context, Name string) (EmailClient, error) {
	acc := common.CtxGetAccount(ctx).(*account.Account)
	emailcfg := acc.GetToolByName(Name)
	if emailcfg == nil {
		return nil, fmt.Errorf("email tool not found")
	}
	client, err := common.ProxyPool().GetConnection(Name, func() (common.ProxyConnection, error) {
		return newIMAPClient(acc, emailcfg)
	})
	if err != nil {
		return nil, err
	}
	return client.(*IMAPClient), nil
}

func newIMAPClient(acc *account.Account, emailcfg *account.Tool) (*IMAPClient, error) {
	emailcfgPara := emailcfg.Parameters
	// imap
	hostPort := strings.Split(emailcfgPara["imapHost"].(string), ":")
	port := 993
	host := hostPort[0]
	if len(hostPort) >= 2 {
		port, _ = strconv.Atoi(hostPort[1])
	}

	cfg := &EmailServerConfig{
		Protocol: "imap",
		Timeout:  30 * time.Second,
		UseSSL:   true,
		SMTP: &SMTPConfig{
			Timeout: 30 * time.Second,
			UseSSL:  true,
		},
	}
	cfg.Username = emailcfgPara["user"].(string)
	cfg.Password = emailcfgPara["pass"].(string)
	cfg.Host = host
	cfg.Port = port

	// stmp
	hostPort = strings.Split(emailcfgPara["smtpHost"].(string), ":")
	port = 465
	host = hostPort[0]
	if len(hostPort) >= 2 {
		port, _ = strconv.Atoi(hostPort[1])
	}
	cfg.SMTP.Host = host
	cfg.SMTP.Port = port

	var c *client.Client
	var err error

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)

	if cfg.UseSSL {
		c, err = client.DialTLS(addr, nil)
	} else {
		c, err = client.Dial(addr)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to dial IMAP server: %v", err)
	}

	c.Timeout = cfg.Timeout
	if err := c.Login(cfg.Username, cfg.Password); err != nil {
		c.Logout()
		return nil, fmt.Errorf("IMAP login failed: %v", err)
	}

	return &IMAPClient{
		imapClient: c,
		config:     cfg,
		lastUsed:   time.Now(),
		createdAt:  time.Now(),
	}, nil
}

func (c *IMAPClient) Close() error {
	if c.imapClient == nil {
		return nil
	}
	go func() {
		c.imapClient.Logout()
		c.imapClient.Close()
		logger.Info("IMAP client closed", "username", c.config.Username)
	}()
	return nil
}

func (c *IMAPClient) IsHealthy() bool {
	return c.imapClient != nil && c.imapClient.State() == imap.ConnectedState
}

func (c *IMAPClient) GetLastUsed() time.Time {
	return c.lastUsed
}
func (c *IMAPClient) SetLastUsed(t time.Time) {
	c.lastUsed = t
}
func (c *IMAPClient) GetCreatedAt() time.Time {
	return c.createdAt
}

func (c *IMAPClient) CreateFolder(name string) error {
	if c.imapClient == nil {
		return errors.New("imap client disconnected")
	}

	if name == "" {
		return errors.New("folder name cannot be empty")
	}

	name = strings.TrimSuffix(strings.TrimPrefix(name, "/"), "/")

	return c.imapClient.Create(name)
}

func (c *IMAPClient) RemoveFolder(name string) error {
	if c.imapClient == nil {
		return errors.New("imap client disconnected")
	}

	if name == "" {
		return errors.New("folder name cannot be empty")
	}

	name = strings.TrimSuffix(strings.TrimPrefix(name, "/"), "/")

	return c.imapClient.Delete(name)
}

func (c *IMAPClient) FetchEmails(req FetchEmailsRequest) ([]EmailMessage, int64, error) {
	if c.imapClient == nil {
		return nil, 0, errors.New("imap client disconnected")
	}

	mbox, err := c.imapClient.Select(req.Remote, false)
	if err != nil {
		return nil, 0, fmt.Errorf("select folder failed: %w", err)
	}

	if mbox.Messages == 0 {
		return []EmailMessage{}, 0, nil
	}

	seqSet := new(imap.SeqSet)
	if req.UID != 0 {
		seqSet.AddRange(req.UID, req.UID)
	} else {
		end := mbox.Messages
		if end < uint32(req.Offset)+1 {
			return []EmailMessage{}, 0, nil
		}
		start := end - uint32(req.Offset)

		itemsEnd := start
		var itemsStart uint32
		if itemsEnd <= uint32(req.Limit) {
			itemsStart = 1
		} else {
			itemsStart = itemsEnd - uint32(req.Limit) + 1
		}
		seqSet.AddRange(itemsStart, itemsEnd)
	}

	fetchItems := []imap.FetchItem{
		imap.FetchEnvelope,
		imap.FetchUid,
		imap.FetchFlags,
		imap.FetchInternalDate,
	}
	if req.UID != 0 && req.UIDBody {
		fetchItems = append(fetchItems, imap.FetchRFC822)
	}

	msgChan := make(chan *imap.Message, 2)
	done := make(chan error, 1)

	go func() {
		if req.UID != 0 {
			done <- c.imapClient.UidFetch(seqSet, fetchItems, msgChan)
		} else {
			done <- c.imapClient.Fetch(seqSet, fetchItems, msgChan)
		}
	}()

	var messages []EmailMessage
	for msg := range msgChan {
		if msg == nil {
			continue
		}
		emailMsg, err := parseIMAPMessage(req.Remote, msg)
		if err != nil {
			log.Printf("[Email] parse email UID=%d failed: %v", msg.Uid, err)
			continue
		}
		messages = append(messages, emailMsg)
	}

	if err := <-done; err != nil {
		return nil, 0, fmt.Errorf("fetch emails failed: %w", err)
	}

	return messages, int64(mbox.Messages), nil
}

func (c *IMAPClient) SearchEmails(req SearchEmailsRequest) ([]EmailMessage, error) {
	if c.imapClient == nil {
		return nil, errors.New("imap client disconnected")
	}

	_, err := c.imapClient.Select(req.Remote, false)
	if err != nil {
		return nil, fmt.Errorf("select folder failed: %w", err)
	}

	criteria := imap.NewSearchCriteria()
	if req.Query != "" {
		criteria.Text = []string{req.Query}
	}
	if req.From != "" {
		criteria.Header.Set("From", req.From)
	}
	if req.To != "" {
		criteria.Header.Set("To", req.To)
	}
	if req.Subject != "" {
		criteria.Header.Set("Subject", req.Subject)
	}

	if req.Since != "" {
		if t, err := time.Parse(time.RFC3339, req.Since); err == nil {
			criteria.Since = t
		}
	}
	if req.Before != "" {
		if t, err := time.Parse(time.RFC3339, req.Before); err == nil {
			criteria.Before = t
		}
	}

	if req.Unread {
		criteria.WithoutFlags = []string{imap.SeenFlag}
	}

	uids, err := c.imapClient.Search(criteria)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}

	if len(uids) == 0 {
		return []EmailMessage{}, nil
	}

	if req.Limit > 0 && len(uids) > req.Limit {
		uids = uids[:req.Limit]
	}

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uids...)

	msgChan := make(chan *imap.Message, len(uids))
	done := make(chan error, 1)

	go func() {
		done <- c.imapClient.UidFetch(seqSet, []imap.FetchItem{
			imap.FetchEnvelope,
			imap.FetchUid,
			imap.FetchFlags,
			imap.FetchRFC822,
		}, msgChan)
	}()

	var messages []EmailMessage
	for msg := range msgChan {
		if msg == nil {
			continue
		}
		emailMsg, err := parseIMAPMessage(req.Remote, msg)
		if err != nil {
			continue
		}
		messages = append(messages, emailMsg)
	}

	if err := <-done; err != nil {
		return nil, fmt.Errorf("fetch search result failed: %w", err)
	}

	return messages, nil
}

func (c *IMAPClient) SendEmail(remote string, htmlBody []byte, req SendEmailRequest) error {
	cfg := c.config.SMTP
	if cfg.Host == "" {
		return errors.New("smtp server not configured")
	}

	e := email.NewEmail()

	if req.From == "" {
		e.From = c.config.Username
	} else {
		e.From = req.From
	}

	e.To = req.To
	e.Cc = req.Cc
	e.Bcc = req.Bcc
	e.Subject = req.Subject
	e.HTML = htmlBody

	for _, att := range req.Attachments {
		_, _ = e.Attach(bytes.NewReader(att.Content), att.FileName, att.ContentType)
	}

	smtpAddr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	auth := smtp.PlainAuth("", c.config.Username, c.config.Password, cfg.Host)

	var err error
	if cfg.UseSSL {
		err = e.SendWithTLS(smtpAddr, auth, &tls.Config{ServerName: cfg.Host})
	} else {
		err = e.Send(smtpAddr, auth)
	}

	if err != nil {
		return err
	}

	return nil
}

func (c *IMAPClient) SaveToDrafts(remote string, htmlBody []byte, req SendEmailRequest) error {
	remote = strings.TrimPrefix(remote, "/")
	_, err := c.imapClient.Select(remote, false)
	if err != nil {
		return fmt.Errorf("select drafts: %w", err)
	}

	e := email.NewEmail()
	e.From = req.From
	if e.From == "" {
		e.From = c.config.Username
	}
	e.To = req.To
	e.Cc = req.Cc
	e.Bcc = req.Bcc
	e.Subject = req.Subject
	e.HTML = htmlBody

	raw, err := e.Bytes()
	if err != nil {
		return err
	}

	flags := []string{imap.DraftFlag} // "\Draft"

	return c.imapClient.Append(remote, flags, time.Now(), bytes.NewReader(raw))
}

func (c *IMAPClient) ListAttachment(req FetchEmailsRequest) ([]*EmailMessage, error) {
	if c.imapClient == nil {
		return nil, errors.New("client disconnected")
	}

	_, err := c.imapClient.Select(req.Remote, false)
	if err != nil {
		return nil, err
	}

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uint32(req.UID))
	items := []imap.FetchItem{imap.FetchBodyStructure, imap.FetchUid}

	messages := make(chan *imap.Message, 1)
	done := make(chan error, 1)
	go func() {
		done <- c.imapClient.UidFetch(seqSet, items, messages)
	}()

	var msg *imap.Message
	for m := range messages {
		msg = m
		break
	}

	if err := <-done; err != nil {
		return nil, err
	}
	if msg == nil || msg.BodyStructure == nil {
		return nil, errors.New("mail not found")
	}

	var attachments []*EmailMessage
	parseBodyStructure(msg.BodyStructure, 1, &attachments)

	return attachments, nil
}

func (c *IMAPClient) MarkEmails(req common.MarkRequest) error {
	if c.imapClient == nil {
		return errors.New("imap client disconnected")
	}

	remotes := strings.Split(strings.TrimSuffix(strings.TrimPrefix(req.Remote, "/"), "/"), "/")
	if len(remotes) <= 0 {
		return errors.New("invalid UID")
	}
	uid, _ := strconv.ParseUint(remotes[1], 10, 32)

	_, err := c.imapClient.Select(remotes[0], false)
	if err != nil {
		return err
	}

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uint32(uid))

	if len(req.Flags) > 0 {
		if err := c.imapClient.UidStore(seqSet, imap.AddFlags, req.Flags, nil); err != nil {
			return err
		}
	}

	if len(req.Clear) > 0 {
		if err := c.imapClient.UidStore(seqSet, imap.RemoveFlags, req.Clear, nil); err != nil {
			return err
		}
	}

	return nil
}

func (c *IMAPClient) MoveEmail(req common.MoveFileRequest) error {
	if c.imapClient == nil {
		return errors.New("imap client disconnected")
	}

	srcFolderAndUid := strings.Split(req.SrcRemote, "/")
	dstFolderAndUid := strings.Split(req.DstRemote, "/")
	uid, _ := strconv.ParseUint(srcFolderAndUid[1], 10, 32)
	_, err := c.imapClient.Select(srcFolderAndUid[0], false)
	if err != nil {
		return err
	}

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uint32(uid))

	return c.imapClient.UidMove(seqSet, dstFolderAndUid[0])
}

func (c *IMAPClient) CopyEmail(req common.MoveFileRequest) error {
	if c.imapClient == nil {
		return errors.New("imap client disconnected")
	}

	srcFolderAndUid := strings.Split(req.SrcRemote, "/")
	dstFolderAndUid := strings.Split(req.DstRemote, "/")
	uid, _ := strconv.ParseUint(srcFolderAndUid[1], 10, 32)
	_, err := c.imapClient.Select(srcFolderAndUid[0], false)
	if err != nil {
		return err
	}

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uint32(uid))

	return c.imapClient.UidCopy(seqSet, dstFolderAndUid[0])
}

func (c *IMAPClient) DeleteEmails(folder string, uids []uint32) error {
	if c.imapClient == nil {
		return errors.New("imap client disconnected")
	}
	if len(uids) == 0 {
		return nil
	}

	_, err := c.imapClient.Select(folder, false)
	if err != nil {
		return err
	}

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uids...)

	item := imap.FormatFlagsOp(imap.AddFlags, true)
	flags := []interface{}{imap.DeletedFlag}
	if err := c.imapClient.UidStore(seqSet, item, flags, nil); err != nil {
		logger.Error("Mark as deleted failed.", "error", err)
		return err
	}

	if err := c.imapClient.Expunge(nil); err != nil {
		logger.Error("Expunge failed.", "error", err)
		return err
	}

	return nil
}

func (c *IMAPClient) ListFolders() ([]EmailMessage, error) {
	if c.imapClient == nil {
		return nil, errors.New("imap client disconnected")
	}

	mailboxes := make(chan *imap.MailboxInfo, 10)
	done := make(chan error, 1)

	go func() {
		done <- c.imapClient.List("", "*", mailboxes)
	}()

	var folders []EmailMessage
	for mailbox := range mailboxes {
		// Check if the folder has children folders
		hasChildren := true
		for _, attr := range mailbox.Attributes {
			if strings.EqualFold(attr, "\\Noinferiors") {
				hasChildren = false
				break
			}
		}

		// Check if the folder is selectable
		isSelectable := true
		for _, attr := range mailbox.Attributes {
			if strings.EqualFold(attr, "\\Noselect") {
				isSelectable = false
				break
			}
		}

		hasChildren = hasChildren
		// Add selectable folders
		if isSelectable {
			folders = append(folders, EmailMessage{
				Object: common.Object{
					Name:     mailbox.Name,
					IsBucket: false,
					IsDir:    true,
					ModTime:  time.Now().Format(time.RFC3339),
					Path:     mailbox.Name,
				},
				Ext: EmailMessageExt{
					Flags: mailbox.Attributes,
				},
				//Attributes:  mailbox.Attributes,
				//HasChildren: hasChildren,
			})
		}
	}

	if err := <-done; err != nil {
		return nil, fmt.Errorf("list folders failed: %w", err)
	}

	return folders, nil
}

func (c *IMAPClient) GetAttachment(uid uint32, folder, attachmentName string, readBody bool) (*EmailAttachment, []byte, error) {
	if c.imapClient == nil {
		return nil, nil, errors.New("imap client disconnected")
	}

	_, err := c.imapClient.Select(folder, false)
	if err != nil {
		return nil, nil, fmt.Errorf("select folder failed: %w", err)
	}

	seqSet := new(imap.SeqSet)
	seqSet.AddNum(uid)

	msgChan := make(chan *imap.Message, 1)
	done := make(chan error, 1)
	go func() {
		done <- c.imapClient.UidFetch(seqSet, []imap.FetchItem{imap.FetchBodyStructure}, msgChan)
	}()

	var msg *imap.Message
	select {
	case msg = <-msgChan:
	case <-done:
	}

	if err := <-done; err != nil {
		return nil, nil, fmt.Errorf("fetch structure failed: %w", err)
	}
	if msg == nil || msg.BodyStructure == nil {
		return nil, nil, errors.New("message or structure not found")
	}

	partNum := findAttachmentPart(msg.BodyStructure, attachmentName)
	if partNum == "" {
		return nil, nil, fmt.Errorf("attachment %s not found", attachmentName)
	}

	if !readBody {
		return &EmailAttachment{
			FileName:    attachmentName,
			Size:        0,
			ContentType: "newsun/email",
		}, []byte{}, nil
	}

	fetchItem := imap.FetchItem("BODY[" + partNum + "]")
	msgChan2 := make(chan *imap.Message, 1)
	done2 := make(chan error, 1)

	go func() {
		done2 <- c.imapClient.UidFetch(seqSet, []imap.FetchItem{fetchItem}, msgChan2)
	}()

	var msg2 *imap.Message
	select {
	case msg2 = <-msgChan2:
	case <-done2:
	}

	if err := <-done2; err != nil {
		return nil, nil, fmt.Errorf("fetch part failed: %w", err)
	}
	if msg2 == nil {
		return nil, nil, errors.New("empty part response")
	}

	var body []byte
	for _, r := range msg2.Body {
		body, _ = io.ReadAll(r)
		break
	}
	if len(body) == 0 {
		return nil, nil, errors.New("attachment body is empty")
	}

	var part *imap.BodyStructure
	var encoding string
	part = getBodyStructurePart(msg.BodyStructure, partNum)
	if part != nil {
		encoding = part.Encoding
	}

	attachmentData, err := decodeContent(body, encoding)
	if err != nil {
		return nil, nil, err
	}

	ctype := "application/octet-stream"
	if part != nil {
		ctype = fmt.Sprintf("%s/%s", part.MIMEType, part.MIMESubType)
	}

	return &EmailAttachment{
		FileName:    attachmentName,
		Size:        int64(len(attachmentData)),
		ContentType: ctype,
	}, attachmentData, nil
}
