package main

import (
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/dedis/matchertext/go/markup/minml"

	"github.com/dedis/matchertext/go/markup/minml/cmd/server_structs"
	"github.com/fsnotify/fsnotify"
)

// reloadScript is appended to every rendered HTML file.
// It opens an SSE connection to /___reload and reloads the page on events.
const reloadScript = `<script>
(function() {
  var delay = 1000;
  function connect() {
    var es = new EventSource("/___reload");
    es.addEventListener("reload", function() {
      window.location.reload();
    });
    es.addEventListener("shutdown", function() {
      es.close();
      showStopped();
    });
    es.onerror = function() {
      es.close();
      setTimeout(function() {
        connect();
        delay = Math.min(delay * 2, 10000);
      }, delay);
    };
    es.onopen = function() { delay = 1000; };
  }
  function showStopped() {
    var overlay = document.createElement("div");
    overlay.style.cssText = "position:fixed;top:0;left:0;width:100%;height:100%;" +
      "background:rgba(0,0,0,0.85);color:#fff;display:flex;align-items:center;" +
      "justify-content:center;z-index:999999;font-family:system-ui,sans-serif";
    overlay.innerHTML = '<div style="text-align:center">' +
      '<h1 style="font-size:2rem;margin:0 0 0.5rem">Server stopped</h1>' +
      '<p style="margin:0;opacity:0.7">The development server is no longer running.</p></div>';
    document.body.appendChild(overlay);
  }
  connect();
})();
</script>
`

// Server starts a local HTTP server that serves converted MinML files.
// It copies the source path (file or directory) into a BuildTarget (in-memory
// or on-disk), converts all MinML files to HTML (with live-reload script
// injection) or XML, then serves the result on the given port. Source files
// are watched for changes and automatically re-converted, triggering browser
// reloads via SSE.
func Server(path string, port string, noOpen, diskBuild bool, extensions []string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	fi, err := os.Stat(absPath)
	if err != nil {
		return err
	}

	// Create the build target (in-memory or on-disk)
	var target server_structs.BuildTarget
	if diskBuild {
		target = server_structs.NewDiskTarget("")
	} else {
		target = server_structs.NewMemoryTarget()
	}
	if err := target.Init(); err != nil {
		return err
	}
	defer func() { _ = target.Cleanup() }()
	if dt, ok := target.(*server_structs.DiskTarget); ok {
		log.Printf("Disk build directory: %s", dt.Root())
	}

	// Copy all source files into the build target
	var rootDir, singleFile string
	if fi.IsDir() {
		rootDir = absPath
		if err := copyFSToTarget(absPath, target); err != nil {
			return err
		}
	} else {
		rootDir = filepath.Dir(absPath)
		singleFile = absPath
		if err := copyFileToTarget(absPath, filepath.Base(absPath), target); err != nil {
			return err
		}
	}

	// Convert all minml files to html/xml files
	err = fs.WalkDir(target.FS(), ".", func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		return convertFile(target, p, extensions)
	})
	if err != nil {
		return err
	}

	watcher, err := newWatcher(rootDir, singleFile == "")
	if err != nil {
		return err
	}
	defer watcher.Close()

	events := make(chan fsnotify.Event)
	go watchEvents(watcher, singleFile == "", events)

	// SSE client tracker
	clients := &server_structs.SseClients{}

	// On ctrl+C / SIGTERM: notify browsers, clean up, exit
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	handler := newServerHandler(target, clients)
	srvErrCh := make(chan error, 1)

	log.Printf("Serving on http://localhost:%s", port)
	go func() {
		srvErrCh <- http.ListenAndServe(":"+port, handler)
	}()

	// Auto open the link in the browser
	if !noOpen {
		openBrowser("http://localhost:" + port)
	}

	// Debounce: collect events for 100ms before acting.
	// Deduplicates rapid-fire events from editors.
	debounce := time.NewTimer(0)
	<-debounce.C // drain initial fire
	defer debounce.Stop()

	pending := make(map[string]fsnotify.Op)
	for {
		select {
		case <-sigCh:
			clients.Notify("shutdown")
			time.Sleep(100 * time.Millisecond) // let SSE flush
			return nil
		case err := <-srvErrCh:
			return err
		case ev, ok := <-events:
			if !ok {
				return nil
			}
			pending[ev.Name] = ev.Op
			debounce.Reset(100 * time.Millisecond)
		case <-debounce.C:
			if handleWatchBatch(pending, rootDir, singleFile, target, extensions) {
				clients.Notify("reload")
			}
			pending = make(map[string]fsnotify.Op)
		}
	}
}

// newServerHandler builds the HTTP handler serving converted files and SSE reload events.
func newServerHandler(target server_structs.BuildTarget, clients *server_structs.SseClients) http.Handler {
	mux := http.NewServeMux()

	// SSE endpoint for live reload
	mux.HandleFunc("/___reload", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming not supported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		flusher.Flush()

		ch := clients.Add()
		defer clients.Remove(ch)

		for {
			select {
			case event := <-ch:
				fmt.Fprintf(w, "event: %s\ndata: ok\n\n", event)
				flusher.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})

	// File server for everything else
	mux.Handle("/", http.FileServer(http.FS(target.FS())))

	return &server_structs.LoggingHandler{Handler: mux}
}

// resolveRelPath maps an observed filesystem path to its slash-separated target
// path. In single-file mode (singleFile != ""), events for any other path are ignored.
func resolveRelPath(file, rootDir, singleFile string) (string, bool) {
	cleanFile := filepath.Clean(file)
	if singleFile != "" {
		if cleanFile != filepath.Clean(singleFile) {
			return "", false
		}
		return filepath.Base(cleanFile), true
	}

	rel, err := filepath.Rel(filepath.Clean(rootDir), cleanFile)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// handleWatchBatch applies a debounced batch of filesystem events to target.
// It reports whether any target files changed.
func handleWatchBatch(pending map[string]fsnotify.Op, rootDir, singleFile string, target server_structs.BuildTarget, extensions []string) bool {
	rebuilt := false
	for file, op := range pending {
		relPath, ok := resolveRelPath(file, rootDir, singleFile)
		if !ok {
			continue
		}

		info, statErr := os.Stat(file)
		if op&(fsnotify.Remove|fsnotify.Rename) != 0 && os.IsNotExist(statErr) {
			_ = target.RemoveFile(relPath)
			if isMinml, ext := minml.IsMinmlFile(relPath, extensions); isMinml {
				base := relPath[:len(relPath)-len(ext)]
				_ = target.RemoveFile(base + "html")
				_ = target.RemoveFile(base + "xml")
			}
			log.Printf("Removed: %s", relPath)
			rebuilt = true
			continue
		}
		if statErr != nil {
			if !os.IsNotExist(statErr) {
				log.Println(statErr)
			}
			continue
		}
		if info.IsDir() {
			continue
		}

		if err := copyFileToTarget(file, relPath, target); err != nil {
			log.Println(err)
			continue
		}
		if err := convertFile(target, relPath, extensions); err != nil {
			log.Println(err)
		}
		log.Printf("Rebuilt: %s", relPath)
		rebuilt = true
	}
	return rebuilt
}

// convertFile reads a file from the BuildTarget, converts it from MinML to
// HTML with live-reload script injection, or to XML for an ![xml] document,
// writes the result back, and removes the source file.
// Non-matching extensions are ignored.
func convertFile(target server_structs.BuildTarget, relPath string, extensions []string) error {
	isMinml, extension := minml.IsMinmlFile(relPath, extensions)
	if !isMinml {
		return nil
	}

	// Read source from the build target
	data, err := fs.ReadFile(target.FS(), relPath)
	if err != nil {
		return fmt.Errorf("reading %s: %w", relPath, err)
	}
	defer func() { _ = target.RemoveFile(relPath) }()

	// Convert MinML to HTML or XML
	out, err := minml.ConvertString(string(data))
	if err != nil {
		return fmt.Errorf("converting %s: %w", relPath, err)
	}

	// Inject the live-reload script into HTML; a script would make XML malformed.
	outExt := "xml"
	if !minml.IsXMLDocument(data) {
		out += reloadScript
		outExt = "html"
	}

	// Write the output to the build target
	outPath := relPath[:len(relPath)-len(extension)] + outExt
	if err := target.WriteFile(outPath, []byte(out)); err != nil {
		return fmt.Errorf("writing %s: %w", outPath, err)
	}
	return nil
}

// copyFSToTarget recursively copies all files from a directory into the BuildTarget.
func copyFSToTarget(srcDir string, target server_structs.BuildTarget) error {
	return fs.WalkDir(os.DirFS(srcDir), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		return copyFileToTarget(filepath.Join(srcDir, p), p, target)
	})
}

// copyFileToTarget reads a file from disk and writes it into the BuildTarget
// at the given relative path.
func copyFileToTarget(srcPath, relPath string, target server_structs.BuildTarget) error {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("reading %s: %w", srcPath, err)
	}
	return target.WriteFile(relPath, data)
}

// newWatcher creates an fsnotify watcher for dir, optionally watching all
// subdirectories recursively.
func newWatcher(dir string, recursive bool) (*fsnotify.Watcher, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	if !recursive {
		if err := watcher.Add(dir); err != nil {
			_ = watcher.Close()
			return nil, err
		}
		return watcher, nil
	}

	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return watcher.Add(path)
		}
		return nil
	})
	if err != nil {
		_ = watcher.Close()
		return nil, err
	}
	return watcher, nil
}

// watchEvents forwards relevant filesystem events from watcher to changed.
// Editor temp files are filtered out. When recursive is true, newly created
// subdirectories are added to watcher.
func watchEvents(watcher *fsnotify.Watcher, recursive bool, changed chan<- fsnotify.Event) {
	defer close(changed)

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) != 0 {
				// Skip editor temp files
				if strings.HasSuffix(event.Name, "~") || strings.HasPrefix(filepath.Base(event.Name), ".") {
					continue
				}
				// Watch newly created directories in directory mode
				if recursive && event.Op&fsnotify.Create != 0 {
					if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
						_ = watcher.Add(event.Name)
						continue
					}
				}
				changed <- event
				// Re-add after rename/create to handle atomic saves
				if event.Op&(fsnotify.Create|fsnotify.Rename) != 0 {
					_ = watcher.Add(filepath.Dir(event.Name))
				}
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			log.Println("watch error:", err)
		}
	}
}

// openBrowser opens the launched web servers index.html webpage
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	default:
		return
	}
	_ = cmd.Start()
}
