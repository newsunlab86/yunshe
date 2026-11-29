package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	dingtalkdoc1 "github.com/alibabacloud-go/dingtalk/doc_1_0"
	dingtalkdoc2 "github.com/alibabacloud-go/dingtalk/doc_2_0"
	dingtalkoauth2 "github.com/alibabacloud-go/dingtalk/oauth2_1_0"
	dingtalkstorage1 "github.com/alibabacloud-go/dingtalk/storage_1_0"
	dingtalkstorage2 "github.com/alibabacloud-go/dingtalk/storage_2_0"
	dingtalkwiki "github.com/alibabacloud-go/dingtalk/wiki_2_0"
	teaUtil "github.com/alibabacloud-go/tea-utils/v2/service"
	"github.com/alibabacloud-go/tea/tea"

	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
)

var (
	ErrNotFound = errors.New("dingdrive: object not found")
	ErrIsDir    = errors.New("dingdrive: is directory")
	ErrNotDir   = errors.New("dingdrive: not a directory")
)

const (
	dingMaxListPageSize = int32(30)
	dingNodeTypeFolder  = "FOLDER" //DOC/WORKBOOK/MIND/FOLDER
)

type DingDriveStorage struct {
	wikiCli     *dingtalkwiki.Client
	doc1Cli     *dingtalkdoc1.Client
	doc2Cli     *dingtalkdoc2.Client
	storage2Cli *dingtalkstorage2.Client
	storage1Cli *dingtalkstorage1.Client
	tokenExpiry time.Time
	unionId     string
	accessToken string

	lastUsed  time.Time
	createdAt time.Time
}

func newDingDriveStorage(accessToken string, tokenExpiry time.Time, unionId string) (*DingDriveStorage, error) {
	cliCfg := &openapi.Config{
		Protocol: tea.String("https"),
		RegionId: tea.String("central"),
	}
	wikiCli, err := dingtalkwiki.NewClient(cliCfg)
	if err != nil {
		return nil, err
	}
	doc1Cli, err := dingtalkdoc1.NewClient(cliCfg)
	if err != nil {
		return nil, err
	}
	doc2Cli, err := dingtalkdoc2.NewClient(cliCfg)
	if err != nil {
		return nil, err
	}
	storage2Cli, err := dingtalkstorage2.NewClient(cliCfg)
	if err != nil {
		return nil, err
	}
	storage1Cli, err := dingtalkstorage1.NewClient(cliCfg)
	if err != nil {
		return nil, err
	}
	return &DingDriveStorage{
		wikiCli:     wikiCli,
		doc1Cli:     doc1Cli,
		doc2Cli:     doc2Cli,
		storage2Cli: storage2Cli,
		storage1Cli: storage1Cli,
		accessToken: accessToken,
		tokenExpiry: tokenExpiry,
		unionId:     unionId,
		lastUsed:    time.Now(),
		createdAt:   time.Now(),
	}, nil
}

type dingAppToken struct {
	accessToken string
	expiresAt   time.Time
}

var (
	dingAppTokenMu    sync.Mutex
	dingAppTokenCache = make(map[string]dingAppToken)
)

const (
	dingDefaultTokenTTL   = 7200 * time.Second
	dingTokenRefreshAhead = 5 * time.Minute
)

func NewDingDriveStorage(corpId, clientId, secretId, userId string) (*DingDriveStorage, error) {
	if userId == "" {
		return nil, errors.New("dingdrive: user_id is empty")
	}
	accessToken, err := dingAccessToken(corpId, clientId, secretId)
	if err != nil {
		return nil, fmt.Errorf("dingdrive: get app accessToken failed: %w", err)
	}
	unionId, err := dingUnionIdByTopapi(accessToken, "topapi/v2/user/get", map[string]string{"userid": userId})
	if err != nil {
		return nil, err
	}
	return newDingDriveStorage(accessToken, dingTokenExpiry(corpId, clientId), unionId)
}

func dingTokenExpiry(corpId, clientId string) time.Time {
	dingAppTokenMu.Lock()
	defer dingAppTokenMu.Unlock()
	return dingAppTokenCache[corpId+"|"+clientId].expiresAt
}

func dingUnionIdByTopapi(accessToken, apiPath string, payload map[string]string) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost,
		"https://oapi.dingtalk.com/"+apiPath+"?access_token="+url.QueryEscape(accessToken),
		bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := common.GetRobotProxyClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
		Result  struct {
			UnionId string `json:"unionid"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.ErrCode != 0 || out.Result.UnionId == "" {
		return "", fmt.Errorf("dingdrive: %s failed: %s(%d)", apiPath, out.ErrMsg, out.ErrCode)
	}
	return out.Result.UnionId, nil
}

func dingAccessToken(corpId, clientId, secretId string) (string, error) {
	if clientId == "" || secretId == "" {
		return "", errors.New("dingdrive: client_id or secret_id is empty")
	}
	cacheKey := corpId + "|" + clientId
	dingAppTokenMu.Lock()
	cached, ok := dingAppTokenCache[cacheKey]
	dingAppTokenMu.Unlock()
	if ok && cached.accessToken != "" && time.Now().Before(cached.expiresAt) {
		return cached.accessToken, nil
	}
	authCli, err := dingtalkoauth2.NewClient(&openapi.Config{
		Protocol: tea.String("https"),
		RegionId: tea.String("central"),
	})
	if err != nil {
		return "", err
	}
	var accessToken string
	var ttl time.Duration
	if corpId == "" {
		tokenResp, err := authCli.GetAccessToken(&dingtalkoauth2.GetAccessTokenRequest{
			AppKey:    tea.String(clientId),
			AppSecret: tea.String(secretId),
		})
		if err != nil {
			return "", err
		}
		if tokenResp.Body == nil || tea.StringValue(tokenResp.Body.AccessToken) == "" {
			return "", errors.New("dingdrive: empty accessToken")
		}
		accessToken = tea.StringValue(tokenResp.Body.AccessToken)
		ttl = time.Duration(tea.Int64Value(tokenResp.Body.ExpireIn)) * time.Second
	} else {
		resp, err := authCli.GetToken(tea.String(corpId), &dingtalkoauth2.GetTokenRequest{
			ClientId:     tea.String(clientId),
			ClientSecret: tea.String(secretId),
			GrantType:    tea.String("client_credentials"),
		})
		if err != nil {
			return "", err
		}
		if resp.Body == nil || tea.StringValue(resp.Body.AccessToken) == "" {
			return "", errors.New("dingdrive: empty accessToken")
		}
		accessToken = tea.StringValue(resp.Body.AccessToken)
		ttl = time.Duration(tea.Int32Value(resp.Body.ExpiresIn)) * time.Second
	}
	if ttl <= 0 {
		ttl = dingDefaultTokenTTL
	}
	expiresAt := time.Now().Add(ttl - dingTokenRefreshAhead)
	dingAppTokenMu.Lock()
	dingAppTokenCache[cacheKey] = dingAppToken{accessToken: accessToken, expiresAt: expiresAt}
	dingAppTokenMu.Unlock()
	return accessToken, nil
}

func (d *DingDriveStorage) Close() error {
	logger.Info("Closing DingDrive connection, ", "unionId", d.unionId)
	return nil
}

func (d *DingDriveStorage) IsHealthy() bool {
	if d.wikiCli == nil {
		return false
	}
	if d.tokenExpiry.IsZero() {
		return true
	}
	return time.Now().Before(d.tokenExpiry)
}

func (d *DingDriveStorage) GetLastUsed() time.Time {
	return d.lastUsed
}

func (d *DingDriveStorage) SetLastUsed(t time.Time) {
	d.lastUsed = t
}

func (d *DingDriveStorage) GetCreatedAt() time.Time {
	return d.createdAt
}

func cleanPath(p string) string {
	p = path.Clean("/" + p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

func (d *DingDriveStorage) myWorkspace() (*dingtalkwiki.GetMineWorkspaceResponseBodyWorkspace, bool) {
	headers := &dingtalkwiki.GetMineWorkspaceHeaders{}
	headers.XAcsDingtalkAccessToken = tea.String(d.accessToken)

	request := &dingtalkwiki.GetMineWorkspaceRequest{
		OperatorId: tea.String(d.unionId),
	}

	resp, _err := d.wikiCli.GetMineWorkspaceWithOptions(request, headers, &teaUtil.RuntimeOptions{})
	if _err != nil {
		logger.Error("Failed to get wiki workspace, ", "err", _err)
		return nil, false
	}
	if resp == nil || resp.Body == nil || resp.Body.Workspace == nil {
		return nil, false
	}

	return resp.Body.Workspace, true
}

func (d *DingDriveStorage) parseRemotePath(remotePath string) (workspaceId string, actualPath string, err error) {
	remotePath = strings.TrimPrefix(remotePath, "/")
	parts := strings.SplitN(remotePath, "/", 2)

	if len(parts) == 0 || parts[0] == "" {
		return "", "", fmt.Errorf("invalid remote path format, expected /workspaceId/path")
	}

	workspaceId = parts[0]
	if len(parts) > 1 {
		actualPath = parts[1]
	}

	return workspaceId, actualPath, nil
}

func (d *DingDriveStorage) listNodes(parentNodeId, nextToken string, maxResults int32) (*dingtalkwiki.ListNodesResponseBody, error) {
	if maxResults <= 0 || maxResults > dingMaxListPageSize {
		maxResults = dingMaxListPageSize
	}
	headers := &dingtalkwiki.ListNodesHeaders{
		XAcsDingtalkAccessToken: tea.String(d.accessToken),
	}
	req := &dingtalkwiki.ListNodesRequest{
		OperatorId:   tea.String(d.unionId),
		ParentNodeId: tea.String(parentNodeId),
		MaxResults:   tea.Int32(maxResults),
	}
	if nextToken != "" {
		req.NextToken = tea.String(nextToken)
	}
	resp, err := d.wikiCli.ListNodesWithOptions(req, headers, &teaUtil.RuntimeOptions{})
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Body == nil {
		return &dingtalkwiki.ListNodesResponseBody{}, nil
	}
	return resp.Body, nil
}

func (d *DingDriveStorage) getNode(nodeId string) (*dingtalkwiki.GetNodeResponseBodyNode, error) {
	if nodeId == "" {
		return nil, ErrNotFound
	}
	headers := &dingtalkwiki.GetNodeHeaders{
		XAcsDingtalkAccessToken: tea.String(d.accessToken),
	}
	req := &dingtalkwiki.GetNodeRequest{
		OperatorId: tea.String(d.unionId),
	}
	resp, err := d.wikiCli.GetNodeWithOptions(tea.String(nodeId), req, headers, &teaUtil.RuntimeOptions{})
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Body == nil || resp.Body.Node == nil {
		return nil, ErrNotFound
	}
	return resp.Body.Node, nil
}

func nodeModTime(s string) string {
	if s == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Format(time.RFC3339)
}

func (d *DingDriveStorage) dentryIds(dentryUuid string) (spaceId string, dentryId string, err error) {
	if dentryUuid == "" {
		return "", "", ErrNotFound
	}
	headers := &dingtalkdoc2.GetDentryIdByUuidHeaders{
		XAcsDingtalkAccessToken: tea.String(d.accessToken),
	}
	req := &dingtalkdoc2.GetDentryIdByUuidRequest{
		OperatorId: tea.String(d.unionId),
	}
	resp, err := d.doc2Cli.GetDentryIdByUuidWithOptions(tea.String(dentryUuid), req, headers, &teaUtil.RuntimeOptions{})
	if err != nil {
		return "", "", err
	}
	if resp == nil || resp.Body == nil {
		return "", "", errors.New("dingdrive: get dentry id failed: empty response")
	}
	spaceId = tea.StringValue(resp.Body.SpaceId)
	dentryId = tea.StringValue(resp.Body.DentryId)
	if spaceId == "" || dentryId == "" {
		return "", "", fmt.Errorf("dingdrive: empty spaceId/dentryId for dentryUuid %s", dentryUuid)
	}
	return spaceId, dentryId, nil
}

func (d *DingDriveStorage) Workspace2Obj(ws *dingtalkwiki.GetMineWorkspaceResponseBodyWorkspace) (*common.Object, error) {
	if ws == nil {
		return nil, ErrNotFound
	}
	obj := common.Object{
		Path:     tea.StringValue(ws.WorkspaceId),
		Name:     tea.StringValue(ws.Name),
		IsDir:    true,
		ModTime:  tea.StringValue(ws.ModifiedTime),
		Size:     0,
		IsBucket: false,
		MimeType: "",
	}
	return &obj, nil
}

func (d *DingDriveStorage) Stat(p string) (*common.Object, error) {
	ws, found := d.myWorkspace()
	if !found || ws == nil {
		return nil, ErrNotFound
	}

	_, remotePath, err := d.parseRemotePath(p)
	if remotePath == "/" {
		return d.Workspace2Obj(ws)
	}

	p = cleanPath(p)
	nodeId := path.Base(remotePath)
	node, err := d.getNode(nodeId)
	if err != nil {
		return nil, err
	}
	if node == nil {
		return nil, ErrNotFound
	}
	obj := common.Object{
		Path:     p,
		Name:     tea.StringValue(node.Name),
		IsDir:    tea.StringValue(node.Type) == dingNodeTypeFolder,
		Size:     tea.Int64Value(node.Size),
		ModTime:  nodeModTime(tea.StringValue(node.ModifiedTime)),
		IsBucket: false,
		MimeType: tea.StringValue(node.Extension),
	}
	return &obj, nil
}

func (d *DingDriveStorage) List(p string, offset, limit int) (*ListResult, error) {
	if limit <= 0 || limit > MAX_LIST_LIMIT {
		limit = MAX_LIST_LIMIT
	}
	ws, found := d.myWorkspace()
	if !found || ws == nil {
		return nil, ErrNotFound
	}

	if p == "/" || p == "" {
		obj, err := d.Workspace2Obj(ws)
		if err != nil {
			return nil, err
		}
		return &ListResult{List: []common.Object{*obj}, Total: int64(1)}, nil
	}

	workspaceId, remotePath, err := d.parseRemotePath(p)
	if err != nil {
		return nil, err
	}
	var parentId string
	if remotePath == "/" || remotePath == "" {
		parentId = tea.StringValue(ws.RootNodeId)
	} else {
		parentId = path.Base(remotePath)
	}

	var (
		list      []common.Object
		nextToken string
		skipped   int
		total     int64
	)
	for {
		body, err := d.listNodes(parentId, nextToken, dingMaxListPageSize)
		if err != nil {
			return nil, err
		}
		for _, item := range body.Nodes {
			total++
			if skipped < offset {
				skipped++
				continue
			}
			if len(list) < limit {
				obj := common.Object{
					Path:     path.Join(workspaceId, remotePath, tea.StringValue(item.NodeId)),
					Name:     tea.StringValue(item.Name),
					IsDir:    tea.StringValue(item.Type) == dingNodeTypeFolder,
					Size:     tea.Int64Value(item.Size),
					ModTime:  nodeModTime(tea.StringValue(item.ModifiedTime)),
					IsBucket: false,
					MimeType: tea.StringValue(item.Extension),
				}
				list = append(list, obj)
			}
		}
		nextToken = tea.StringValue(body.NextToken)
		if nextToken == "" {
			break
		}
	}
	if list == nil {
		list = []common.Object{}
	}
	return &ListResult{List: list, Total: total}, nil
}

func (d *DingDriveStorage) splitRemotePath(remotePath string) (string, string) {
	remotePath = strings.TrimPrefix(remotePath, "/")
	remotePath = strings.TrimSuffix(remotePath, "/")
	seg := strings.Split(remotePath, "/")

	var parentId string
	var name string
	if len(seg) == 1 {
		ws, found := d.myWorkspace()
		if !found || ws == nil {
			return "", ""
		}
		parentId = tea.StringValue(ws.RootNodeId)
		name = seg[0]
	} else {
		parentId = seg[len(seg)-2]
		name = seg[len(seg)-1]
	}
	return parentId, name
}

func (d *DingDriveStorage) MkdirAll(remotePath string) error {
	workspaceId, actualPath, err := d.parseRemotePath(remotePath)
	if err != nil {
		return err
	}
	remotePath = cleanPath(actualPath)
	if remotePath == "/" || remotePath == "" {
		return nil
	}
	parentId, name := d.splitRemotePath(remotePath)
	if parentId == "" || name == "" {
		return errors.New("dingdrive: split remote path failed")
	}

	headers := &dingtalkdoc1.CreateWorkspaceDocHeaders{}
	headers.XAcsDingtalkAccessToken = tea.String(d.accessToken)

	request := &dingtalkdoc1.CreateWorkspaceDocRequest{
		Name:         tea.String(name),
		DocType:      tea.String(dingNodeTypeFolder),
		OperatorId:   tea.String(d.unionId),
		ParentNodeId: tea.String(parentId),
	}

	resp, err := d.doc1Cli.CreateWorkspaceDocWithOptions(
		tea.String(workspaceId),
		request,
		headers,
		&teaUtil.RuntimeOptions{},
	)
	if err != nil {
		return err
	}
	if resp == nil || resp.Body == nil {
		return errors.New("create workspace doc failed: empty response")
	}

	return nil
}

func (d *DingDriveStorage) WriteFile(p string, content io.Reader) error {
	_, actualPath, err := d.parseRemotePath(p)
	if err != nil {
		return err
	}
	actualPath = cleanPath(actualPath)
	if actualPath == "/" || actualPath == "" {
		return errors.New("dingdrive: cannot write to root")
	}
	parentId, name := d.splitRemotePath(actualPath)
	if parentId == "" || name == "" {
		return errors.New("dingdrive: split remote path failed")
	}

	data, err := io.ReadAll(content)
	if err != nil {
		return err
	}
	data = []byte("create file")
	fileSize := int64(len(data))

	uploadHeaders := &dingtalkstorage2.GetFileUploadInfoHeaders{
		XAcsDingtalkAccessToken: tea.String(d.accessToken),
	}
	uploadReq := &dingtalkstorage2.GetFileUploadInfoRequest{
		Protocol: tea.String("HEADER_SIGNATURE"),
		UnionId:  tea.String(d.unionId),
		Option: &dingtalkstorage2.GetFileUploadInfoRequestOption{
			StorageDriver: tea.String("DINGTALK"),
			PreCheckParam: &dingtalkstorage2.GetFileUploadInfoRequestOptionPreCheckParam{
				Name: tea.String(name),
				Size: tea.Int64(fileSize),
			},
		},
	}
	upInfo, err := d.storage2Cli.GetFileUploadInfoWithOptions(tea.String(parentId), uploadReq, uploadHeaders, &teaUtil.RuntimeOptions{})
	if err != nil {
		return err
	}
	if upInfo == nil || upInfo.Body == nil {
		return errors.New("get upload info failed: empty response")
	}
	uploadKey := tea.StringValue(upInfo.Body.UploadKey)
	sign := upInfo.Body.HeaderSignatureInfo
	if sign == nil || len(sign.ResourceUrls) == 0 {
		return errors.New("get upload info failed: no resource url")
	}
	ossUrl := tea.StringValue(sign.ResourceUrls[0])

	reqOss, err := http.NewRequest(http.MethodPut, ossUrl, bytes.NewReader(data))
	if err != nil {
		return err
	}
	for k, v := range sign.Headers {
		reqOss.Header.Set(k, tea.StringValue(v))
	}
	cli := &http.Client{Timeout: 60 * time.Second}
	respOss, err := cli.Do(reqOss)
	if err != nil {
		return err
	}
	defer respOss.Body.Close()
	if respOss.StatusCode < 200 || respOss.StatusCode >= 300 {
		return fmt.Errorf("oss put failed: %s", respOss.Status)
	}

	commitHeaders := &dingtalkstorage2.CommitFileHeaders{
		XAcsDingtalkAccessToken: tea.String(d.accessToken),
	}
	commitReq := &dingtalkstorage2.CommitFileRequest{
		Name:      tea.String(name),
		UploadKey: tea.String(uploadKey),
		UnionId:   tea.String(d.unionId),
		Option: &dingtalkstorage2.CommitFileRequestOption{
			Size:             tea.Int64(fileSize),
			ConflictStrategy: tea.String("OVERWRITE"),
		},
	}
	_, err = d.storage2Cli.CommitFileWithOptions(tea.String(parentId), commitReq, commitHeaders, &teaUtil.RuntimeOptions{})
	return err
}

func (d *DingDriveStorage) ReadFile(p string) (io.ReadCloser, error) {
	_, actualPath, err := d.parseRemotePath(p)
	if err != nil {
		return nil, err
	}
	parentId, name := d.splitRemotePath(actualPath)
	if parentId == "" || name == "" {
		return nil, errors.New("dingdrive: split remote path failed")
	}

	spaceId, dentryId, err := d.dentryIds(name)
	if err != nil {
		return nil, err
	}

	h := &dingtalkstorage1.GetFileDownloadInfoHeaders{
		XAcsDingtalkAccessToken: tea.String(d.accessToken),
	}
	req := &dingtalkstorage1.GetFileDownloadInfoRequest{
		UnionId: tea.String(d.unionId),
	}
	downResp, err := d.storage1Cli.GetFileDownloadInfoWithOptions(tea.String(spaceId), tea.String(dentryId), req, h, &teaUtil.RuntimeOptions{})
	if err != nil {
		return nil, err
	}
	if downResp == nil || downResp.Body == nil || downResp.Body.HeaderSignatureInfo == nil {
		return nil, errors.New("get download info failed: empty response")
	}
	sign := downResp.Body.HeaderSignatureInfo
	if len(sign.ResourceUrls) == 0 {
		return nil, errors.New("get download info failed: no resource url")
	}
	downUrl := tea.StringValue(sign.ResourceUrls[0])

	reqDown, err := http.NewRequest(http.MethodGet, downUrl, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range sign.Headers {
		reqDown.Header.Set(k, tea.StringValue(v))
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(reqDown)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("download failed %s", resp.Status)
	}
	return resp.Body, nil
}

func (d *DingDriveStorage) Delete(p string) error {
	return d.deleteDentry(p)
}

func (d *DingDriveStorage) Purge(p string) error {
	return d.deleteDentry(p)
}

func (d *DingDriveStorage) deleteDentry(p string) error {
	workspaceId, actualPath, err := d.parseRemotePath(p)
	if err != nil {
		return err
	}
	nodeId := path.Base(actualPath)
	h := &dingtalkdoc1.DeleteWorkspaceDocHeaders{
		XAcsDingtalkAccessToken: tea.String(d.accessToken),
	}
	req := &dingtalkdoc1.DeleteWorkspaceDocRequest{
		OperatorId: tea.String(d.unionId),
	}
	_, err = d.doc1Cli.DeleteWorkspaceDocWithOptions(tea.String(workspaceId), tea.String(nodeId), req, h, &teaUtil.RuntimeOptions{})
	return err
}

func (d *DingDriveStorage) Move(sourcePath, destPath string) error {
	return d.MoveFile(sourcePath, destPath)
}

func (d *DingDriveStorage) MoveFile(sourcePath, destPath string) error {
	srcWorkspaceId, srcPath, err := d.parseRemotePath(sourcePath)
	if err != nil {
		return err
	}
	srcParentId, srcName := d.splitRemotePath(srcPath)
	if srcParentId == "" || srcName == "" {
		return errors.New("dingdrive: split remote path failed")
	}

	srcSpaceId, srcDentryId, err := d.dentryIds(srcName)
	if err != nil {
		return err
	}

	dstWorkspaceId, dstPath, err := d.parseRemotePath(destPath)
	if err != nil {
		return err
	}
	dstParentId, dstName := d.splitRemotePath(dstPath)
	if dstParentId == "" || dstName == "" {
		return errors.New("dingdrive: split remote path failed")
	}
	dstSpaceId, dstParentDentryId, err := d.dentryIds(dstParentId)
	if err != nil {
		return err
	}

	if srcWorkspaceId == dstWorkspaceId && srcParentId == dstParentId {
		return d.renameDentry(srcSpaceId, srcDentryId, dstName)
	}

	headers := &dingtalkdoc2.MoveDentryHeaders{
		XAcsDingtalkAccessToken: tea.String(d.accessToken),
	}
	req := &dingtalkdoc2.MoveDentryRequest{
		OperatorId:       tea.String(d.unionId),
		TargetSpaceId:    tea.String(dstSpaceId),
		ToParentDentryId: tea.String(dstParentDentryId),
	}
	if _, err := d.doc2Cli.MoveDentryWithOptions(tea.String(srcSpaceId), tea.String(srcDentryId), req, headers, &teaUtil.RuntimeOptions{}); err != nil {
		return err
	}

	return nil
}

func (d *DingDriveStorage) Copy(sourcePath, destPath string) error {
	return d.CopyFile(sourcePath, destPath)
}

func (d *DingDriveStorage) CopyFile(sourcePath, destPath string) error {
	_, srcPath, err := d.parseRemotePath(sourcePath)
	if err != nil {
		return err
	}
	srcParentId, srcName := d.splitRemotePath(srcPath)
	if srcParentId == "" || srcName == "" {
		return errors.New("dingdrive: split remote path failed")
	}

	srcSpaceId, srcDentryId, err := d.dentryIds(srcName)
	if err != nil {
		return err
	}

	_, dstPath, err := d.parseRemotePath(destPath)
	if err != nil {
		return err
	}
	dstParentId, dstName := d.splitRemotePath(dstPath)
	if dstParentId == "" || dstName == "" {
		return errors.New("dingdrive: split remote path failed")
	}
	dstSpaceId, dstParentDentryId, err := d.dentryIds(dstParentId)
	if err != nil {
		return err
	}

	headers := &dingtalkdoc2.CopyDentryHeaders{
		XAcsDingtalkAccessToken: tea.String(d.accessToken),
	}
	req := &dingtalkdoc2.CopyDentryRequest{
		OperatorId:       tea.String(d.unionId),
		TargetSpaceId:    tea.String(dstSpaceId),
		ToParentDentryId: tea.String(dstParentDentryId),
		Name:             tea.String(dstName),
	}
	_, err = d.doc2Cli.CopyDentryWithOptions(tea.String(srcSpaceId), tea.String(srcDentryId), req, headers, &teaUtil.RuntimeOptions{})
	return err
}

func (d *DingDriveStorage) renameDentry(spaceId, dentryId, newName string) error {
	headers := &dingtalkdoc2.RenameDentryHeaders{
		XAcsDingtalkAccessToken: tea.String(d.accessToken),
	}
	req := &dingtalkdoc2.RenameDentryRequest{
		Name:       tea.String(newName),
		OperatorId: tea.String(d.unionId),
	}
	_, err := d.doc2Cli.RenameDentryWithOptions(tea.String(spaceId), tea.String(dentryId), req, headers, &teaUtil.RuntimeOptions{})
	return err
}

func (d *DingDriveStorage) Rename(p, newName string) error {
	_, actualPath, err := d.parseRemotePath(cleanPath(p))
	if err != nil {
		return err
	}
	nodeId := path.Base(actualPath)
	spaceId, dentryId, err := d.dentryIds(nodeId)
	if err != nil {
		return err
	}
	return d.renameDentry(spaceId, dentryId, newName)
}
