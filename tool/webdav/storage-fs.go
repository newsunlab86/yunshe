package webdav

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/storage"
	"golang.org/x/net/webdav"
)

type storageFS struct {
	conf      *common.WebdavConfig
	account   *account.Account
	statCache map[string]os.FileInfo
	statMu    sync.RWMutex
}

func statCacheKey(fs, remote string) string {
	remote = strings.ReplaceAll(remote, "\\", "/")
	return fs + ":" + strings.Trim(remote, "/")
}
func (mfs *storageFS) getStatCache(key string) (os.FileInfo, bool) {
	mfs.statMu.RLock()
	defer mfs.statMu.RUnlock()
	if mfs.statCache == nil {
		return nil, false
	}
	info, ok := mfs.statCache[key]
	return info, ok
}

func (mfs *storageFS) setStatCache(key string, info os.FileInfo) {
	mfs.statMu.Lock()
	defer mfs.statMu.Unlock()
	if mfs.statCache == nil {
		mfs.statCache = make(map[string]os.FileInfo)
	}
	mfs.statCache[key] = info
}

func (mfs *storageFS) clearStatCache() {
	mfs.statMu.Lock()
	defer mfs.statMu.Unlock()
	mfs.statCache = make(map[string]os.FileInfo)
}
func (mfs *storageFS) OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (webdav.File, error) {
	// logger.Info("OpenFile", "name", name, "flag", flag, "perm", perm)

	dir, fs, remote := mfs.matchDirectory(name)
	if dir == nil {
		logger.Error("OpenFile error", "name", name)
		return nil, os.ErrNotExist
	}

	if dir.Name == "/" {
		return &storageFile{
			mfs:       mfs,
			mountName: dir.Name,
			fs:        fs,
			remote:    remote,
			store:     nil, // root storage is nil
			writeBuf:  nil,
			reader:    nil,
		}, nil
	}

	tool := mfs.account.GetTool(fs)
	if tool == nil {
		logger.Error("OpenFile GetTool error", "fs", fs)
		return nil, os.ErrNotExist
	}

	store, err := storage.GetStorage(tool.Type, tool.Parameters, fs)
	if err != nil {
		logger.Error("OpenFile GetStorage error", "fsName", fs, "err", err)
		return nil, err
	}

	writeBuf := &bytes.Buffer{}
	if flag&os.O_RDONLY != 0 {
		writeBuf = nil
	}

	if flag&os.O_CREATE != 0 {
		logger.Info("OpenFile Create", "remotePath", remote)
		err := store.WriteFile(remote, bytes.NewReader([]byte{}))
		if err != nil {
			return nil, err
		}
		return &storageFile{
			mfs:       mfs,
			mountName: dir.Name,
			fs:        fs,
			remote:    remote,
			store:     store,
			writeBuf:  writeBuf,
			info: &_FileInfo{
				name:    remote,
				isDir:   false,
				size:    0,
				mode:    0644,
				modTime: time.Now(),
			},
			reader: nil,
		}, nil
	}

	return &storageFile{
		mfs:       mfs,
		mountName: dir.Name,
		fs:        fs,
		remote:    remote,
		store:     store,
		writeBuf:  writeBuf,
		reader:    nil,
	}, nil
}

func (mfs *storageFS) Stat(ctx context.Context, name string) (os.FileInfo, error) {
	dir, fs, remote := mfs.matchDirectory(name)
	//logger.Info("multiDirFS.Stat", "name", name, "dir", *dir, "subPath", subPath)
	if dir == nil {
		logger.Error("multiDirFS Stat error", "name", name)
		return nil, os.ErrNotExist
	}

	if dir.Name == "/" {
		return &_FileInfo{
			name:    "root",
			isDir:   true,
			size:    0,
			mode:    os.ModeDir | 0755,
			modTime: time.Now(),
		}, nil
	}

	if remote == "" || remote == "/" {
		return &_FileInfo{
			name:    dir.Name,
			isDir:   true,
			size:    0,
			mode:    os.ModeDir | 0755,
			modTime: time.Now(),
		}, nil
	}

	cacheKey := statCacheKey(fs, remote)
	if cacheInfo, ok := mfs.getStatCache(cacheKey); ok {
		//logger.Info("Stat cache hit", "key", cacheKey)
		return cacheInfo, nil
	}

	tool := mfs.account.GetTool(fs)
	if tool == nil {
		logger.Error("multiDirFSStat GetTool error", "fs", fs)
		return nil, os.ErrNotExist
	}
	store, err := storage.GetStorage(tool.Type, tool.Parameters, fs)
	if err != nil {
		logger.Error("multiDirFS Stat GetStorage error", "fs", fs, "err", err)
		return nil, err
	}
	stat, err := store.Stat(remote)
	if err != nil || stat == nil {
		logger.Error("multiDirFS Stat error", "fs", fs, "remote", remote, "err", err)
		return nil, os.ErrNotExist
	}
	return mfs.objectToFileInfo(stat), nil
}

func (mfs *storageFS) Mkdir(ctx context.Context, name string, perm os.FileMode) error {
	logger.Info("Mkdir", "name", name, "perm", perm)
	dir, fs, remote := mfs.matchDirectory(name)
	if dir == nil || dir.Name == "/" {
		return os.ErrNotExist
	}
	tool := mfs.account.GetTool(fs)
	if tool == nil {
		return os.ErrNotExist
	}
	store, err := storage.GetStorage(tool.Type, tool.Parameters, fs)
	if err != nil {
		return err
	}
	return store.MkdirAll(remote)
}

func (mfs *storageFS) RemoveAll(ctx context.Context, name string) error {
	dir, fs, remote := mfs.matchDirectory(name)
	if dir == nil || dir.Name == "/" {
		return os.ErrNotExist
	}
	tool := mfs.account.GetTool(fs)
	if tool == nil {
		return os.ErrNotExist
	}
	store, err := storage.GetStorage(tool.Type, tool.Parameters, fs)
	if err != nil {
		return err
	}
	info, err := store.Stat(remote)
	if err != nil || info == nil {
		return err
	}
	if info.IsDir {
		return store.Purge(remote)
	}
	return store.Delete(remote)
}

func (mfs *storageFS) Rename(ctx context.Context, oldName, newName string) error {
	oldDir, oldFS, oldRemote := mfs.matchDirectory(oldName)
	newDir, newFS, newRemote := mfs.matchDirectory(newName)

	if oldDir == nil || newDir == nil || oldDir.Name == "/" || newDir.Name == "/" {
		return os.ErrNotExist
	}

	if oldFS != newFS {
		return webdav.ErrForbidden
	}

	tool := mfs.account.GetTool(oldFS)
	if tool == nil {
		return os.ErrNotExist
	}
	store, err := storage.GetStorage(tool.Type, tool.Parameters, oldFS)
	if err != nil {
		return err
	}
	return store.Move(oldRemote, newRemote)
}

func (mfs *storageFS) matchDirectory(path string) (*account.WebdavDirectory, string, string) {
	// dav/mountName/subRemote
	if !strings.HasPrefix(path, mfs.conf.Path) { // no webdav service prefix
		logger.Error("matchDirectory", "path", path, "error", "path not in webdav config")
		return nil, "", ""
	}

	// remove webdav service prefix: /webdavName/subPath
	path = strings.TrimPrefix(path, mfs.conf.Path)
	if path == "/" || path == "" {
		return &account.WebdavDirectory{Name: "/"}, "", ""
	}

	for _, wd := range mfs.account.Fields.Properties.Webdav.Directory {
		mountPath := "/" + wd.Name
		if !strings.HasPrefix(path, mountPath) { // Path: fs:/remote
			continue
		}

		// path = mountName/subRemote
		subRemote := strings.TrimPrefix(path, mountPath)

		fsName := wd.Path
		fsRemote := "/"
		remoteList := strings.SplitN(wd.Path, ":", 2)
		if len(remoteList) == 2 {
			fsName = remoteList[0]
			fsRemote = remoteList[1]
		}
		fullRemote := strings.TrimRight(fsRemote, "/") + "/" + strings.TrimLeft(subRemote, "/")
		return &wd, fsName, fullRemote
	}
	return nil, "", ""
}

func (mfs *storageFS) objectToFileInfo(obj *common.Object) *_FileInfo {
	modTime := time.Now()
	if obj.ModTime != "" {
		if t, err := time.Parse(time.RFC3339, obj.ModTime); err == nil {
			modTime = t
		}
	}
	mode := fs.FileMode(0644)
	if obj.IsDir {
		mode = os.ModeDir | 0755
	}
	return &_FileInfo{
		name:    obj.Name,
		size:    obj.Size,
		mode:    mode,
		modTime: modTime,
		isDir:   obj.IsDir,
	}
}

type storageFile struct {
	store     storage.Storage
	mountName string
	fs        string
	remote    string
	writeBuf  *bytes.Buffer
	mfs       *storageFS
	info      os.FileInfo
	reader    *bytes.Reader
}

func (f *storageFile) Close() error {
	// logger.Info("storageFile Close", "path", f.path)
	if f.IsRoot() {
		return nil
	}

	if f.writeBuf != nil && f.writeBuf.Len() > 0 {
		err := f.store.WriteFile(f.remote, f.writeBuf)
		if err != nil {
			f.writeBuf.Reset()
			return err
		}
		f.writeBuf.Reset()
	}
	if f.reader != nil {
		f.reader.Reset([]byte{})
	}
	return nil
}

func (f *storageFile) Read(p []byte) (n int, err error) {
	//logger.Info("storageFile Read", "path", f.remote, "len", len(p))
	if f.IsRoot() {
		return 0, io.EOF
	}

	if f.info == nil {
		return 0, io.EOF
	}
	if f.info.IsDir() {
		return 0, io.EOF
	}

	if err := f.readFile(); err != nil {
		return 0, err
	}

	return f.reader.Read(p)
}

func (f *storageFile) readFile() error {
	if f.reader != nil {
		return nil
	}
	reader, err := f.store.ReadFile(f.remote)
	if err != nil {
		return err
	}
	defer reader.Close()

	content, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	f.reader = bytes.NewReader(content)
	return nil
}

func (f *storageFile) Seek(offset int64, whence int) (int64, error) {
	// logger.Info("storageFile Seek", "offset", offset, "whence", whence)
	if f.IsRoot() {
		return 0, &os.PathError{Op: "seek", Path: f.remote, Err: os.ErrInvalid}
	}

	if err := f.readFile(); err != nil {
		return 0, err
	}

	return f.reader.Seek(offset, whence)
}

func (f *storageFile) IsRoot() bool {
	return f.store == nil
}

func (f *storageFile) Readdir(count int) (fis []os.FileInfo, err error) {
	// logger.Info("storageFile Readdir", "path", f.remote, "isRoot", f.IsRoot())
	if f.IsRoot() { // root dir
		for _, dp := range f.mfs.account.Fields.Properties.Webdav.Directory {
			fis = append(fis, &_FileInfo{
				name:    dp.Name,
				isDir:   true,
				mode:    os.ModeDir | 0755,
				modTime: time.Now(),
			})
		}
		return fis, nil
	}

	listResult, err := f.store.List(f.remote, 0, 10000)
	if err != nil {
		logger.Error("storageFile Readdir error", "path", f.remote, "err", err)
		return nil, err
	}

	for _, item := range listResult.List {
		fileInfo := f.mfs.objectToFileInfo(&item)
		fis = append(fis, fileInfo)

		cachePath := statCacheKey(f.fs, item.Path)
		// logger.Info("Add stat cache", "path", cachePath)
		f.mfs.setStatCache(cachePath, fileInfo)
	}

	if count > 0 && len(fis) > count {
		fis = fis[:count]
	}

	return fis, nil
}

func (f *storageFile) Stat() (fs.FileInfo, error) {
	// logger.Info("storageFile.Stat", "path", f.path)
	if f.IsRoot() { // root dir
		f.info = &_FileInfo{
			name:    "root",
			isDir:   true,
			mode:    os.ModeDir | 0755,
			modTime: time.Now(),
		}
		return f.info, nil
	}
	if f.remote == "/" || f.remote == "" {
		f.info = &_FileInfo{
			name:    f.mountName,
			isDir:   true,
			mode:    os.ModeDir | 0755,
			modTime: time.Now(),
		}
		return f.info, nil
	}

	cachePath := statCacheKey(f.fs, f.remote)
	if cacheInfo, ok := f.mfs.getStatCache(cachePath); ok {
		// logger.Info("Stat cache hit", "path", cachePath)
		f.info = cacheInfo
		return f.info, nil
	}

	stat, err := f.store.Stat(f.remote)
	if err != nil {
		logger.Error("storageFile Stat error", "path", f.remote, "err", err)
		return nil, os.ErrNotExist
	}
	f.info = f.mfs.objectToFileInfo(stat)
	return f.info, nil
}

func (f *storageFile) Write(p []byte) (n int, err error) {
	logger.Info("storageFile Write", "path", f.remote, "len", len(p))
	if f.writeBuf != nil {
		return f.writeBuf.Write(p)
	}
	return 0, &os.PathError{Op: "write", Path: f.remote, Err: os.ErrInvalid}
}

type _FileInfo struct {
	name    string
	size    int64
	mode    fs.FileMode
	modTime time.Time
	isDir   bool
}

func (f *_FileInfo) Name() string       { return f.name }
func (f *_FileInfo) Size() int64        { return f.size }
func (f *_FileInfo) Mode() fs.FileMode  { return f.mode }
func (f *_FileInfo) ModTime() time.Time { return f.modTime }
func (f *_FileInfo) IsDir() bool        { return f.isDir }
func (f *_FileInfo) Sys() any           { return nil }
func (fi *_FileInfo) ContentType(ctx context.Context) (string, error) {
	if fi.IsDir() {
		return "", webdav.ErrNotImplemented
	}
	ext := filepath.Ext(fi.name)
	mt := mime.TypeByExtension(ext)
	if mt == "" {
		mt = "application/octet-stream"
	}
	return mt, nil
}
