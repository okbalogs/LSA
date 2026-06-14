package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"mime"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ---------- configuration (override via environment) ----------

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

var (
	home, _   = os.UserHomeDir()
	lsaDir    = envOr("LSA_DIR", filepath.Join(home, ".lsa"))
	diskPath  = filepath.Join(lsaDir, "bliss.img")
	kernPath  = filepath.Join(lsaDir, "kernel")
	initrdP   = filepath.Join(lsaDir, "initrd.img")
	cmdlineP  = filepath.Join(lsaDir, "cmdline.txt")
	statePath = filepath.Join(lsaDir, "state.gz")
	qmpSock   = filepath.Join(lsaDir, "qmp.sock")
	pidPath   = filepath.Join(lsaDir, "lsa.pid")
	sharePath = envOr("LSA_SHARE", filepath.Join(home, "Downloads", "lsa-share"))
	memMB     = envOr("LSA_MEM", "4096")
	vcpus     = envOr("LSA_CPUS", "2")
	adbPort   = envOr("LSA_ADB_PORT", "5555")

	// path to the spoofing script bundled alongside the lsa binary
	spoofScript = ""
	idcFile     = ""
)

func init() {
	// locate support files relative to the executable
	self, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(self)
		// check alongside binary first, then in the source tree
		candidates := []string{
			dir,
			filepath.Join(home, "Documents", "antigravity", "splendid-tesla"),
		}
		for _, d := range candidates {
			if spoofScript == "" {
				p := filepath.Join(d, "spoof-guest.sh")
				if _, err := os.Stat(p); err == nil {
					spoofScript = p
				}
			}
			if idcFile == "" {
				p := filepath.Join(d, "virtio-touch.idc")
				if _, err := os.Stat(p); err == nil {
					idcFile = p
				}
			}
		}
	}
}

// ---------- helpers ----------

func die(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "lsa: "+format+"\n", a...)
	os.Exit(1)
}

func info(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "lsa: "+format+"\n", a...)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func vmPID() int {
	b, err := os.ReadFile(pidPath)
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if pid <= 0 {
		return 0
	}
	// check the process is actually alive
	if err := syscall.Kill(pid, 0); err != nil {
		return 0
	}
	return pid
}

func running() bool { return vmPID() != 0 }

// ---------- QMP (QEMU control socket) ----------

func qmpConnect() (net.Conn, *bufio.Reader, error) {
	conn, err := net.DialTimeout("unix", qmpSock, 3*time.Second)
	if err != nil {
		return nil, nil, err
	}
	r := bufio.NewReader(conn)
	r.ReadString('\n') // greeting banner
	fmt.Fprintln(conn, `{"execute":"qmp_capabilities"}`)
	qmpReadReturn(r)
	return conn, r, nil
}

// read lines until one contains "return" or "error" (skip async events)
func qmpReadReturn(r *bufio.Reader) map[string]any {
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil
		}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		if _, ok := m["return"]; ok {
			return m
		}
		if _, ok := m["error"]; ok {
			return m
		}
	}
}

func qmpCommand(cmd string) map[string]any {
	conn, r, err := qmpConnect()
	if err != nil {
		die("cannot reach VM control socket: %v", err)
	}
	defer conn.Close()
	fmt.Fprintln(conn, cmd)
	return qmpReadReturn(r)
}

// ---------- ADB helpers ----------

func adbTarget() string { return "localhost:" + adbPort }

// adbRun executes an adb command and returns combined output + error.
func adbRun(args ...string) (string, error) {
	full := append([]string{"-s", adbTarget()}, args...)
	out, err := exec.Command("adb", full...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// adbReady ensures the VM is running and ADB is connected.
func adbReady() {
	if !running() {
		cmdStart()
	}
	// retry connect — first boot takes a while
	for i := 0; i < 90; i++ {
		out, _ := exec.Command("adb", "connect", adbTarget()).CombinedOutput()
		s := string(out)
		if strings.Contains(s, "connected") || strings.Contains(s, "already") {
			return
		}
		time.Sleep(2 * time.Second)
	}
	die("adb could not connect — is USB debugging enabled in Android?")
}

// adb runs an adb command interactively (stdin/stdout/stderr attached).
func adb(args ...string) {
	adbReady()
	full := append([]string{"-s", adbTarget()}, args...)
	c := exec.Command("adb", full...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	c.Run()
}

// waitForBoot blocks until Android reports sys.boot_completed=1 or timeout.
func waitForBoot(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, err := adbRun("shell", "getprop", "sys.boot_completed")
		if err == nil && strings.TrimSpace(out) == "1" {
			return true
		}
		time.Sleep(2 * time.Second)
	}
	return false
}

// ---------- QEMU launch ----------

func qemuArgs(incoming bool) []string {
	args := []string{
		// CPU: host passthrough with KVM leaf hidden + Hyper-V enlightenments
		"-enable-kvm",
		"-cpu", "host,hv_relaxed,hv_spinlocks=0x1fff,hv_vapic,hv_time,kvm=off",
		"-smp", vcpus, "-m", memMB,

		// Display: virtio-vga-gl with GTK+GL backend
		"-device", "virtio-vga-gl,xres=1080,yres=1920",
		"-display", "gtk,gl=on,zoom-to-fit=off",

		// Storage: VirtIO for maximum I/O throughput
		"-drive", "file=" + diskPath + ",if=virtio,format=raw,cache=writeback,aio=threads",

		// Input: host touchscreen passthrough + usb-tablet for absolute coordinates
		"-object", "input-linux,id=touchscreen,evdev=/dev/input/by-path/pci-0000:00:15.0-platform-i2c_designware.0-event",
		"-usb", "-device", "usb-tablet",

		// Network
		"-device", "virtio-net-pci,netdev=n0",
		"-netdev", "user,id=n0,hostfwd=tcp:127.0.0.1:" + adbPort + "-:5555",

		// Memory balloon for dynamic reclaim
		"-device", "virtio-balloon,free-page-reporting=on",

		// Audio
		"-device", "intel-hda", "-device", "hda-duplex,audiodev=snd0",
		"-audiodev", "pa,id=snd0",

		// 9p shared folder (host → guest)
		"-virtfs", "local,path=" + sharePath + ",mount_tag=hostshare,security_model=none",

		// QMP control socket
		"-qmp", "unix:" + qmpSock + ",server,nowait",

		// Window title
		"-name", "LSA-Bliss",
	}

	// direct kernel boot if kernel files were extracted
	if fileExists(kernPath) && fileExists(initrdP) && fileExists(cmdlineP) {
		cl, _ := os.ReadFile(cmdlineP)
		args = append(args,
			"-kernel", kernPath,
			"-initrd", initrdP,
			"-append", strings.TrimSpace(string(cl)),
		)
	}

	if incoming {
		args = append(args, "-incoming", "exec:gzip -dc "+statePath)
	}
	return args
}

func launch(incoming bool) {
	os.MkdirAll(sharePath, 0755) // ensure shared folder exists
	os.Remove(qmpSock)           // remove stale socket if present

	cmd := exec.Command("qemu-system-x86_64", qemuArgs(incoming)...)

	// SDL needs access to the display server, so we must not capture stderr
	// in a way that breaks its initialization. Log stdout to file and send
	// stderr to the log as well, but ensure the process is fully detached
	// so it survives after the lsa CLI exits.
	logFile, err := os.OpenFile(filepath.Join(lsaDir, "qemu.log"),
		os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err == nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}

	// Detach QEMU into its own process group so it doesn't die when the
	// CLI's terminal closes, and inherits the display environment.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}

	// Ensure DISPLAY / WAYLAND_DISPLAY are inherited
	cmd.Env = os.Environ()

	if err := cmd.Start(); err != nil {
		die("failed to start qemu: %v", err)
	}
	os.WriteFile(pidPath, []byte(strconv.Itoa(cmd.Process.Pid)), 0644)

	go func() {
		cmd.Wait()
		if logFile != nil {
			logFile.Close()
		}
	}()
}

// ---------- post-boot automation ----------

// postBootSetup runs after ADB connects on a fresh boot.
// It applies hardware spoofing, mounts the shared folder, pushes the IDC
// config (once), and starts the clipboard sync daemon.
func postBootSetup() {
	var wg sync.WaitGroup

	// wait for Android to finish booting
	info("waiting for Android to finish booting...")
	if !waitForBoot(3 * time.Minute) {
		info("warning: boot_completed not detected within timeout")
		return
	}
	info("boot complete.")

	// --- spoof hardware identity ---
	wg.Add(1)
	go func() {
		defer wg.Done()
		applySpoofing()
	}()

	// --- mount 9p shared folder ---
	wg.Add(1)
	go func() {
		defer wg.Done()
		mount9pShare()
	}()

	// --- push IDC config (once) ---
	wg.Add(1)
	go func() {
		defer wg.Done()
		pushIDCConfig()
	}()

	wg.Wait()
	info("post-boot setup complete.")

	// --- start clipboard sync (runs forever in background) ---
	go clipboardSync()
}

func applySpoofing() {
	if spoofScript == "" {
		info("spoof-guest.sh not found; skipping hardware spoofing")
		return
	}

	// read the script and execute it via adb shell su
	data, err := os.ReadFile(spoofScript)
	if err != nil {
		info("cannot read spoof script: %v", err)
		return
	}

	// ensure adb is running as root
	adbRun("root")
	// wait a moment for adb daemon to restart as root
	time.Sleep(2 * time.Second)

	// push script to guest, then execute it
	if _, err := adbRun("push", spoofScript, "/sdcard/Download/spoof-guest.sh"); err != nil {
		info("failed to push spoof script: %v", err)
		return
	}
	out, err := adbRun("shell", "sh", "/sdcard/Download/spoof-guest.sh")
	if err != nil {
		info("resetprop failed: %v", err)
		// fallback to setprop
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "resetprop ") {
				parts := strings.Fields(line)
				if len(parts) >= 3 {
					prop := parts[1]
					val := strings.Trim(strings.Join(parts[2:], " "), "\"")
					adbRun("shell", fmt.Sprintf("setprop %s '%s'", prop, val))
				}
			}
		}
	} else {
		info("spoofing: %s", out)
	}
}

func mount9pShare() {
	adbRun("root")
	// check if already mounted
	out, _ := adbRun("shell", "mount | grep hostshare")
	if strings.Contains(out, "hostshare") {
		info("9p share already mounted")
		return
	}

	cmds := []string{
		"mkdir -p /mnt/hostshare",
		"mount -t 9p -o trans=virtio,version=9p2000.L hostshare /mnt/hostshare",
	}
	for _, c := range cmds {
		if out, err := adbRun("shell", c); err != nil {
			info("9p mount command failed (%s): %s", c, out)
			return
		}
	}
	info("9p share mounted at /mnt/hostshare")
}

func pushIDCConfig() {
	if idcFile == "" {
		return
	}
	adbRun("root")
	// check if already present
	out, _ := adbRun("shell", "ls /system/usr/idc/Vendor_0627_Product_0001.idc 2>/dev/null")
	if strings.Contains(out, "Vendor_0627") {
		return // already installed
	}

	// remount /system rw, push, remount ro
	adbRun("shell", "mount", "-o", "rw,remount", "/system")
	adbRun("shell", "mkdir -p /system/usr/idc")
	if _, err := adbRun("push", idcFile, "/sdcard/Download/virtio-touch.idc"); err != nil {
		info("failed to push IDC file: %v", err)
		return
	}
	adbRun("shell", "cp /sdcard/Download/virtio-touch.idc /system/usr/idc/Vendor_0627_Product_0001.idc")
	adbRun("shell", "chmod 644 /system/usr/idc/Vendor_0627_Product_0001.idc")
	adbRun("shell", "mount -o ro,remount /system")
	info("IDC config installed (reboot guest for full effect)")
}

// ---------- clipboard sync ----------

func clipboardSync() {
	var lastHash [32]byte

	info("clipboard sync started")
	for {
		if !running() {
			return
		}

		text := getHostClipboard()
		if text == "" {
			time.Sleep(time.Second)
			continue
		}

		h := sha256.Sum256([]byte(text))
		if h == lastHash {
			time.Sleep(time.Second)
			continue
		}
		lastHash = h

		// push into Android clipboard via broadcast
		// escape single quotes for shell
		escaped := strings.ReplaceAll(text, "'", "'\\''")
		adbRun("shell", "am", "broadcast",
			"-a", "clipper.set",
			"-e", "text", "'"+escaped+"'")

		time.Sleep(time.Second)
	}
}

func getHostClipboard() string {
	// try Wayland first
	out, err := exec.Command("wl-paste", "-n").Output()
	if err == nil {
		return strings.TrimSpace(string(out))
	}
	// fall back to X11
	out, err = exec.Command("xclip", "-o", "-selection", "clipboard").Output()
	if err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

// ---------- commands ----------

func cmdStart() {
	if running() {
		fmt.Println("already running")
		return
	}
	if !fileExists(diskPath) {
		die("no disk at %s — run the install step first", diskPath)
	}
	resume := fileExists(statePath)
	launch(resume)

	if resume {
		fmt.Println("resuming from saved state...")
		// wait until the VM reports it is running, then remove the state file
		for i := 0; i < 60; i++ {
			time.Sleep(time.Second)
			conn, r, err := qmpConnect()
			if err != nil {
				continue
			}
			fmt.Fprintln(conn, `{"execute":"query-status"}`)
			resp := qmpReadReturn(r)
			conn.Close()
			if resp != nil {
				if ret, ok := resp["return"].(map[string]any); ok {
					if ret["status"] == "running" {
						os.Remove(statePath)
						fmt.Println("resumed.")
						// post-boot tasks (spoofing, mount, clipboard) in background
						go postBootSetup()
						return
					}
				}
			}
		}
		fmt.Println("warning: resume not confirmed — state file kept")
	} else {
		fmt.Println("booting...")
		// post-boot tasks run in background once ADB becomes available
		go func() {
			// wait for ADB to become reachable before running setup
			for i := 0; i < 90; i++ {
				out, _ := exec.Command("adb", "connect", adbTarget()).CombinedOutput()
				s := string(out)
				if strings.Contains(s, "connected") || strings.Contains(s, "already") {
					postBootSetup()
					return
				}
				time.Sleep(2 * time.Second)
			}
			info("post-boot: adb never connected; skipping setup")
		}()
	}
}

func cmdSuspend() {
	if !running() {
		die("not running")
	}
	fmt.Println("saving VM state (this pauses Android)...")
	uri := "exec:gzip -c > " + statePath
	conn, r, err := qmpConnect()
	if err != nil {
		die("qmp: %v", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"execute":   "migrate",
		"arguments": map[string]string{"uri": uri},
	})
	fmt.Fprintln(conn, string(payload))
	qmpReadReturn(r)
	conn.Close()

	// poll until migration completes
	for i := 0; i < 300; i++ {
		time.Sleep(time.Second)
		resp := qmpCommand(`{"execute":"query-migrate"}`)
		if ret, ok := resp["return"].(map[string]any); ok {
			switch ret["status"] {
			case "completed":
				qmpCommand(`{"execute":"quit"}`)
				os.Remove(pidPath)
				fmt.Println("suspended. `lsa start` resumes instantly.")
				return
			case "failed":
				die("state save failed")
			}
		}
	}
	die("timed out waiting for state save")
}

func cmdStop() {
	if !running() {
		fmt.Println("not running")
		return
	}
	fmt.Println("sending power button (graceful shutdown)...")
	qmpCommand(`{"execute":"system_powerdown"}`)
	for i := 0; i < 30; i++ {
		time.Sleep(time.Second)
		if !running() {
			os.Remove(pidPath)
			fmt.Println("stopped.")
			return
		}
	}
	fmt.Println("guest ignored power button; forcing quit")
	qmpCommand(`{"execute":"quit"}`)
	os.Remove(pidPath)
}

func cmdStatus() {
	switch {
	case running():
		fmt.Printf("running (pid %d, %s MB, adb localhost:%s)\n", vmPID(), memMB, adbPort)
	case fileExists(statePath):
		fmt.Println("suspended (saved state ready — `lsa start` resumes)")
	default:
		fmt.Println("stopped")
	}
}

// ---------- app commands ----------

func cmdShell(extra []string) {
	adb(append([]string{"shell"}, extra...)...)
}

func cmdInstall(apk string) {
	if apk == "" {
		die("usage: lsa install <file.apk>")
	}
	adb("install", "-r", apk)
}

func cmdRun(pkg string) {
	if pkg == "" {
		die("usage: lsa run <package.name>")
	}
	adb("shell", "monkey", "-p", pkg, "-c", "android.intent.category.LAUNCHER", "1")
}

func cmdPush(src, dst string) {
	if dst == "" {
		dst = "/sdcard/Download/"
	}
	adb("push", src, dst)
}

func cmdPull(src, dst string) {
	if dst == "" {
		dst = "."
	}
	adb("pull", src, dst)
}

// cmdType sends the host clipboard into Android as keystrokes.
func cmdType() {
	text := getHostClipboard()
	if text == "" {
		die("clipboard is empty (install wl-clipboard or xclip)")
	}
	// escape for adb shell input text
	text = strings.ReplaceAll(text, " ", "%s")
	text = strings.ReplaceAll(text, "\n", "")
	text = strings.ReplaceAll(text, "'", "\\'")
	adb("shell", "input", "text", text)
}

func cmdListApps() {
	adb("shell", "pm", "list", "packages", "-3")
}

// ---------- lsa open ----------

// cmdOpen opens a URL or local file inside the Android VM.
func cmdOpen(target string) {
	if target == "" {
		die("usage: lsa open <url|filepath>")
	}

	adbReady()

	// detect if target is a URL
	if isURL(target) {
		info("opening URL in Android: %s", target)
		adb("shell", "am", "start", "-a", "android.intent.action.VIEW", "-d", target)
		return
	}

	// it's a local file — resolve absolute path
	abs, err := filepath.Abs(target)
	if err != nil {
		die("cannot resolve path: %v", err)
	}
	if !fileExists(abs) {
		die("file not found: %s", abs)
	}

	// push file to Android
	basename := filepath.Base(abs)
	androidPath := "/sdcard/Download/" + basename
	info("pushing %s → Android...", basename)
	adb("push", abs, androidPath)

	// detect MIME type from extension
	mimeType := guessMIME(abs)

	// open with intent
	info("opening %s (%s) in Android...", basename, mimeType)
	adb("shell", "am", "start",
		"-a", "android.intent.action.VIEW",
		"-d", "file://"+androidPath,
		"-t", mimeType)
}

func isURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https" ||
		u.Scheme == "ftp" || u.Scheme == "mailto"
}

func guessMIME(path string) string {
	ext := filepath.Ext(path)
	if ext == "" {
		return "application/octet-stream"
	}
	// Go's mime package uses the system mime.types database
	t := mime.TypeByExtension(ext)
	if t != "" {
		return t
	}
	// common fallbacks
	switch strings.ToLower(ext) {
	case ".apk":
		return "application/vnd.android.package-archive"
	case ".pdf":
		return "application/pdf"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".mp4":
		return "video/mp4"
	case ".mp3":
		return "audio/mpeg"
	case ".txt":
		return "text/plain"
	case ".html", ".htm":
		return "text/html"
	case ".zip":
		return "application/zip"
	default:
		return "application/octet-stream"
	}
}

// ---------- desktop export ----------

// create a .desktop launcher so the Android app appears in the Pop!_OS menu
func cmdExport(pkg, name string) {
	if pkg == "" {
		die("usage: lsa export <package.name> [Display Name]")
	}
	if name == "" {
		name = pkg
	}
	self, _ := os.Executable()
	entry := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=%s (Android)
Exec=%s run %s
Icon=phone
Categories=Other;
Comment=Android app via LSA
`, name, self, pkg)
	dir := filepath.Join(home, ".local/share/applications")
	os.MkdirAll(dir, 0755)
	dest := filepath.Join(dir, "lsa-"+pkg+".desktop")
	os.WriteFile(dest, []byte(entry), 0755)
	fmt.Println("created", dest)
}

// ---------- main ----------

func usage() {
	fmt.Print(`lsa — Linux Subsystem for Android

  lsa start              boot the VM (auto-resumes if suspended)
                         → auto-mounts shared folder, applies spoofing,
                           starts clipboard sync in background
  lsa suspend            freeze to disk (instant resume later)
  lsa stop               graceful shutdown
  lsa status             show VM state

  lsa shell [cmd]        Android shell (interactive or one-shot)
  lsa install <apk>      install an APK
  lsa run <package>      launch an app (boots VM if needed)
  lsa apps               list installed (user) packages

  lsa push <src> [dst]   copy file host → Android (default /sdcard/Download)
  lsa pull <src> [dst]   copy file Android → host
  lsa open <url|file>    open a URL or push+open a local file in Android

  lsa type               type host clipboard into focused Android field
  lsa export <pkg> [nm]  add app to the Pop!_OS application menu

env overrides: LSA_MEM (MB), LSA_CPUS, LSA_DIR, LSA_SHARE, LSA_ADB_PORT
`)
}

func arg(i int) string {
	if len(os.Args) > i {
		return os.Args[i]
	}
	return ""
}

func main() {
	switch arg(1) {
	case "start":
		cmdStart()
	case "suspend":
		cmdSuspend()
	case "stop":
		cmdStop()
	case "status":
		cmdStatus()
	case "shell":
		cmdShell(os.Args[2:])
	case "install":
		cmdInstall(arg(2))
	case "run":
		cmdRun(arg(2))
	case "apps":
		cmdListApps()
	case "push":
		cmdPush(arg(2), arg(3))
	case "pull":
		cmdPull(arg(2), arg(3))
	case "open":
		cmdOpen(arg(2))
	case "type":
		cmdType()
	case "export":
		cmdExport(arg(2), arg(3))
	default:
		usage()
	}
}
