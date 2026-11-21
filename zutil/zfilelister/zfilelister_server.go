//go:build server && !js

package zfilelister

import (
	"embed"
	"io"
	"net/http"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/gorilla/mux"
	"github.com/torlangballe/zed/zui/zapp"
	"github.com/torlangballe/zed/zui/zimage"
	"github.com/torlangballe/zed/zutil/zfile"
	"github.com/torlangballe/zed/zutil/zfilecache"
	"github.com/torlangballe/zed/zutil/zgeo"
	"github.com/torlangballe/zed/zutil/zlog"
	"github.com/torlangballe/zed/zutil/zrest"
	"github.com/torlangballe/zed/zutil/zslices"
	"github.com/torlangballe/zed/zutil/zstr"
	"github.com/torlangballe/zed/zutil/ztime"
)

//go:embed images
var iconsFS embed.FS

type FileServerCalls struct{}

type FileServer struct {
	IconCache *zfilecache.Cache
	router    *mux.Router
	folders   map[string]string // storeName:baseFolder
}

const urlPrefix = "zfilelister-files"

var (
	MainServer   *FileServer
	addedIconsFS bool
)

func NewFileServer(router *mux.Router, cacheBaseFolder string) *FileServer {
	if !addedIconsFS {
		zapp.AllWebFS.Add(iconsFS, "zfilelister-icons."+cacheBaseFolder)
	}
	// zlog.Info("NewFileServer:", cacheBaseFolder)
	s := &FileServer{}
	s.IconCache = zfilecache.Init(router, cacheBaseFolder, "caches", "zfilelister-icons")
	s.IconCache.DeleteAfter = ztime.Day * 7
	s.IconCache.ServeEmptyImage = true
	s.IconCache.DeleteRatio = 0.1
	s.IconCache.InterceptServeFunc = s.interceptCache
	s.IconCache.NestInHashFolders = false
	s.router = router
	s.folders = map[string]string{}
	return s
}

func (s *FileServer) AddFolder(baseFolder, storeName, servePath string) {
	zfile.MakeDirAllIfNotExists(baseFolder)
	urlBase := zfile.JoinPathParts(urlPrefix, storeName)
	s.folders[storeName] = baseFolder
	zlog.Info("zfilelister.AddFolder:", storeName, urlBase, servePath, baseFolder)
	// zrest.AddFileHandler(s.router, urlBase, baseFolder, s.handleServeFile)
}

func (FileServerCalls) GetDirectory(DirOpts DirOptions, paths *[]string) error {
	return MainServer.getDirectory(DirOpts, paths)
}

func (fs *FileServer) getDirectory(DirOpts DirOptions, paths *[]string) error {
	baseFolder := fs.folders[DirOpts.StoreName]
	folder := zfile.JoinPathParts(baseFolder, DirOpts.PathStub)
	walkOpts := zfile.WalkOptionGiveNameOnly | zfile.WalkOptionGiveFolders
	if DirOpts.ChooseFolders || DirOpts.FoldersOnly {
		walkOpts |= zfile.WalkOptionGiveFolders
	}
	var wildcards string
	if len(DirOpts.AllowedExtensions) != 0 {
		wildcards = "*" + strings.Join(DirOpts.AllowedExtensions, "\t*")
	}
	err := zfile.Walk(folder, wildcards, walkOpts, func(fpath string, info os.FileInfo) error {
		if DirOpts.FoldersOnly && !info.IsDir() {
			return nil
		}
		if info.IsDir() {
			fpath += "/"
		}
		*paths = append(*paths, fpath)
		return nil
	})
	sort.Strings(*paths)
	if err != nil {
		return err
	}
	return nil
}

func (FileServerCalls) ExpandFilePathsFromPicked(DirOpts DirOptions, paths *[]string) error {
	var all []string
	for _, f := range DirOpts.PickedPaths {
		if strings.HasSuffix(f, "/") {
			files, err := zfile.GetFilesFromPath(f, "", zfile.WalkOptionRecursive)
			zlog.OnError(err, f)
			all = append(all, files...)
		} else {
			all = append(all, f)
		}
	}
	if DirOpts.MaxFiles == 0 {
		*paths = all
		return nil
	}
	for DirOpts.MaxFiles > 0 && len(all) > 0 {
		i := zslices.RandomIndex(all)
		f := all[i]
		zslices.RemoveAt(&all, i)
		*paths = append(*paths, f)
		DirOpts.MaxFiles--
	}
	return nil
}

/*
func (s *FileServer) handleServeFile(w http.ResponseWriter, filepath *string, urlpath string, req *http.Request) bool {
	// if req.Method == http.MethodOptions {
	// zlog.Info("zfilelister.handleServeFile options:", req.URL, req.Header.Get("Origin"))
	zrest.AddCORSHeaders(w, req)
	// return true
	// }
	zlog.Info("zfilelister.handleServeFile:", req.URL, *filepath)
	if s.Token != "" {
		token := req.URL.Query().Get("token")
		if s.Token != token {
			zrest.ReturnAndPrintError(w, req, http.StatusForbidden, "Token needed, not in header.", token, "!=", s.Token, *filepath)
			return false
		}
	}
	if zfile.IsFolder(*filepath) {
		zlog.Info("zfilelister.handleServeFile Dir:", *filepath)
		paths, err := zfile.GetFilesFromPath(*filepath, zfile.WalkOptionGiveNameOnly|zfile.WalkOptionGiveFolders)
		if err != nil {
			zrest.ReturnAndPrintError(w, req, http.StatusInternalServerError, err, *filepath)
			return true
		}
		if len(paths) != 0 {
			lines := strings.Join(paths, "\n")
			w.Write([]byte(lines))
		}
		return true
	}
	if !s.allowDownload {
		return true
	}
	return false // handle by zrest.AddFileHandler
}
*/

func (s *FileServer) interceptCache(w http.ResponseWriter, req *http.Request, fpath *string) bool {
	const prefix = "images/zcore/zfilelister/icons/"
	// fmt.Println("FS:intercept:", req.URL, *fpath)
	ext := path.Ext(*fpath)
	var path string
	if ext == "" && strings.HasSuffix(req.URL.Path, "/") {
		ext = ".folder_"
	} else {
		if zstr.StringsContain(zfile.ImageExtensions, ext) {
			return s.serveThumb(w, req, fpath)
		}
	}
	docPath := prefix + "document.png"
	if ext == "" {
		path = docPath
	} else {
		path = prefix + ext[1:] + ".png"
	}
	file, err := iconsFS.Open(path)
	if err != nil && path != docPath {
		file, err = iconsFS.Open(docPath)
	}
	if err == nil {
		_, err = io.Copy(w, file)
		zlog.OnError(err)
		return true
	}
	return true
}

var fileReplacer = strings.NewReplacer(
	"\\", "_",
	"/", "_",
	":", "_",
	" ", "_",
)

func (s *FileServer) serveThumb(w http.ResponseWriter, req *http.Request, fpath *string) bool {
	var rest string
	size, _ := zgeo.SizeFromString(req.URL.Query().Get("size"))
	if size.IsNull() {
		zrest.ReturnAndPrintError(w, req, http.StatusBadRequest, "no size parameter", req.URL.String())
		return false
	}
	name := fileReplacer.Replace(*fpath)
	if !s.IconCache.IsCached(name) {
		prefix := zfile.JoinPathParts(s.IconCache.WorkDir, cachePrefix) + "/"
		if !zstr.HasPrefix(*fpath, prefix, &rest) {
			return false
		}
		var data []byte
		storeName, _ := zstr.SplitInTwo(rest, "/")
		baseFolder := s.folders[storeName]
		imagePath := zfile.JoinPathParts(baseFolder, rest)
		img, _, err := zimage.GoImageFromFile(imagePath)
		if err == nil {
			img, err = zimage.GoImageShrunkInto(img, size, true)
		}
		if err == nil {
			data, err = zimage.GoImageJPEGData(img, 95)
		}
		if err == nil {
			var n2 string
			n2, err = s.IconCache.CacheFromData(data, name)
			zlog.Info("serveThumb cache it:", req.URL, n2, err)
		}
		if err != nil {
			zrest.ReturnAndPrintError(w, req, http.StatusInternalServerError, "error reading/shrinking/jpegging/caching image", baseFolder, imagePath, err, imagePath)
			return false
		}
	}
	file, _ := s.IconCache.GetPathForName(name)
	zlog.Info("serveThumb:", req.URL, file, zfile.Exists(file))
	http.ServeFile(w, req, file)
	return true
}
