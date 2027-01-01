package container

import (
	"fmt"
	"path"
	"strconv"
	"strings"
)

// withNS 把 nerdctl 的全局 flag 插到子命令之前；其他运行时原样返回。
func withNS(rt Runtime, ns string, argv ...string) []string {
	out := []string{rt.Bin()}
	if rt == RuntimeNerdctl && ns != "" {
		out = append(out, "--namespace", ns)
	}
	return append(out, argv...)
}

const jsonFormat = "{{json .}}"

// Explicit field templates for the docker CLI. Two reasons to avoid `{{json .}}`:
//  1. Older Docker versions (including 1.13) have formatter contexts with only methods
//     and no exported fields, so `json .` marshals to `{}` for images/stats.
//  2. psFormatDocker deliberately omits .Size: `{{json .}}` includes Size and
//     forces the CLI to query per-container filesystem usage, which can take
//     tens of seconds on busy nodes. Custom formats are as fast as the table.
//
// Field values never contain "|", so it is safe as a separator.
const (
	psFormatDocker     = "{{.ID}}|{{.Image}}|{{.Names}}|{{.Status}}|{{.Ports}}|{{.CreatedAt}}"
	imagesFormatDocker = "{{.ID}}|{{.Repository}}|{{.Tag}}|{{.Size}}|{{.CreatedAt}}"
	statsFormatDocker  = "{{.ID}}|{{.Name}}|{{.CPUPerc}}|{{.MemUsage}}|{{.MemPerc}}|{{.NetIO}}|{{.BlockIO}}"
)

func psArgs(rt Runtime, ns string) []string {
	if rt == RuntimeDocker {
		return withNS(rt, ns, "ps", "-a", "--format", psFormatDocker)
	}
	if rt == RuntimeWSLC {
		argv := []string{"ps", "-a"}
		argv = append(argv, wslcFormat()...)
		return withNS(rt, ns, argv...)
	}
	return withNS(rt, ns, "ps", "-a", "--format", jsonFormat)
}

func inspectArgs(rt Runtime, ns, id string) []string {
	return withNS(rt, ns, "inspect", id)
}

func logsArgs(rt Runtime, ns, id string, tail int, follow, timestamps bool) []string {
	if rt == RuntimeWSLC {
		argv := []string{"logs", "-n", strconv.Itoa(tail)}
		if follow {
			argv = append(argv, "-f")
		}
		if timestamps {
			argv = append(argv, "-t")
		}
		return withNS(rt, ns, append(argv, id)...)
	}
	argv := []string{"logs", "--tail", strconv.Itoa(tail)}
	if timestamps {
		argv = append(argv, "--timestamps")
	}
	if follow {
		argv = append(argv, "-f")
	}
	return withNS(rt, ns, append(argv, id)...)
}

func execArgs(rt Runtime, ns, id, shell string) []string {
	return withNS(rt, ns, "exec", "-it", id, shell)
}

// execShellArgs 是文件会话的非交互 exec：无 TTY（脚本输出可安全解析），
// stdin 版加 -i 供 tar 流导入。脚本由调用方用 posixQuote 语义拼好。
func execShellArgs(rt Runtime, ns, cid, script string, stdin bool) []string {
	argv := []string{"exec"}
	if stdin {
		argv = append(argv, "-i")
	}
	return withNS(rt, ns, append(argv, cid, "sh", "-c", script)...)
}

// cpArgs 构造容器文件复制的 argv。wslc 的 cp 只存在于 container 子命令组下
// （顶层没有 cp 子命令），需要多一层。
func cpArgs(rt Runtime, ns string, args ...string) []string {
	if rt == RuntimeWSLC {
		return withNS(rt, ns, append([]string{"container", "cp"}, args...)...)
	}
	return withNS(rt, ns, append([]string{"cp"}, args...)...)
}

// cpRawArgs 是 docker cp 的导出方向：把容器路径打成 tar 流写到 stdout，
// 路径前缀 "cid:" 由调用方拼好（本地/SSH runner 都不解析它）。
// wslc 的 cp 不支持该方向（dest 为 "-" 时它写出一个名为 "-" 的本地文件），
// WSLC 请用 tarExportArgs。
func cpRawArgs(rt Runtime, ns, cid, remotePath string) []string {
	return cpArgs(rt, ns, cid+":"+remotePath, "-")
}

// tarExportArgs 在容器内把路径打包成 tar 写到 stdout。
// 供不能把 cp 导出到 stdout 的运行时（WSLC）代替 cpRawArgs 使用：
// 与 Put 的 `tar xf -` 导入同一通道（exec），镜像内需有 tar。
// 根 entry 是路径 basename，与 ContainerFileSession 的解包约定一致。
func tarExportArgs(rt Runtime, ns, cid, remotePath string) []string {
	script := "tar cf - -C " + posixQuote(path.Dir(remotePath)) + " " + posixQuote(path.Base(remotePath))
	return execShellArgs(rt, ns, cid, script, false)
}

// action ∈ start/stop/restart/rm/pause/unpause
func actionArgs(rt Runtime, ns, action, id string) ([]string, error) {
	if rt == RuntimeWSLC {
		switch action {
		case "start", "stop", "rm":
			return withNS(rt, ns, action, id), nil
		}
		return nil, fmt.Errorf("unsupported action %q for WSLC runtime", action)
	}
	switch action {
	case "start", "stop", "restart", "rm", "pause", "unpause":
		return withNS(rt, ns, action, id), nil
	}
	return nil, fmt.Errorf("unsupported action %q", action)
}

func renameArgs(rt Runtime, ns, id, newName string) ([]string, error) {
	if rt == RuntimeWSLC {
		return nil, fmt.Errorf("rename not supported for WSLC runtime")
	}
	return withNS(rt, ns, "rename", id, newName), nil
}

func statsArgs(rt Runtime, ns string) []string {
	if rt == RuntimeWSLC {
		argv := []string{"stats"}
		argv = append(argv, wslcFormat()...)
		return withNS(rt, ns, argv...)
	}
	if rt == RuntimeDocker {
		return withNS(rt, ns, "stats", "--no-stream", "--format", statsFormatDocker)
	}
	return withNS(rt, ns, "stats", "--no-stream", "--format", jsonFormat)
}

func imagesArgs(rt Runtime, ns string) []string {
	if rt == RuntimeWSLC {
		argv := []string{"images"}
		argv = append(argv, wslcFormat()...)
		return withNS(rt, ns, argv...)
	}
	if rt == RuntimeDocker {
		return withNS(rt, ns, "images", "--format", imagesFormatDocker)
	}
	return withNS(rt, ns, "images", "--format", jsonFormat)
}

func pullArgs(rt Runtime, ns, image string, o TransferOptions) []string {
	return transferArgv(rt, ns, "pull", image, o)
}

func pushArgs(rt Runtime, ns, image string, o TransferOptions) []string {
	return transferArgv(rt, ns, "push", image, o)
}

// transferArgv 构造 pull/push 的 argv。insecure 参数按运行时注入：
// nerdctl 的 --insecure-registry 是全局 flag 且取 registry 地址为值，
// 放在子命令之前；podman 用命令级 --tls-verify=false；
// docker/wslc 的 CLI 不支持单命令级参数，直接忽略。
func transferArgv(rt Runtime, ns, sub, ref string, o TransferOptions) []string {
	out := withNS(rt, ns)
	if o.Insecure && rt == RuntimeNerdctl {
		if h := registryHost(ref); h != "" {
			out = append(out, "--insecure-registry", h)
		}
	}
	out = append(out, sub)
	if o.Platform != "" && rt != RuntimeWSLC {
		// wslc pull 没有 --platform（选项名未识别），只能忽略。
		out = append(out, "--platform", o.Platform)
	}
	if sub == "pull" && o.AllTags {
		out = append(out, "--all-tags")
	}
	if o.Insecure && rt == RuntimePodman {
		out = append(out, "--tls-verify=false")
	}
	return append(out, ref)
}

// registryHost 从镜像引用里提取 registry 主机段（第一个 / 之前、
// 含 . 或 : 或为 localhost 的部分）；没有 registry 段时返回空。
func registryHost(ref string) string {
	i := strings.Index(ref, "/")
	if i <= 0 {
		return ""
	}
	first := ref[:i]
	if first == "localhost" || strings.ContainsAny(first, ".:") {
		return first
	}
	return ""
}

func tagArgs(rt Runtime, ns, image, repoTag string) []string {
	return withNS(rt, ns, "tag", image, repoTag)
}

func imagePruneArgs(rt Runtime, ns string) []string {
	return withNS(rt, ns, "image", "prune", "-f")
}

func infoArgs(rt Runtime, ns string) []string {
	if rt == RuntimeWSLC {
		argv := []string{"info"}
		argv = append(argv, wslcFormat()...)
		return withNS(rt, ns, argv...)
	}
	return withNS(rt, ns, "info", "--format", jsonFormat)
}

func versionArgs(rt Runtime, ns string) []string {
	if rt == RuntimeWSLC {
		argv := []string{"version"}
		argv = append(argv, wslcFormat()...)
		return withNS(rt, ns, argv...)
	}
	return withNS(rt, ns, "version", "--format", jsonFormat)
}

// historyArgs 构造 history 的 argv；--no-trunc 避免 CreatedBy 被 CLI 截断。
// wslc 没有 history 子命令，其层列表走 wslcImageInspectArgs。
func historyArgs(rt Runtime, ns, imageID string) []string {
	return withNS(rt, ns, "history", "--no-trunc", "--format", jsonFormat, imageID)
}

// historyTableArgs is the fallback for docker CLIs that reject `history --format`
// (Docker 1.13 has no --format flag on history). Output is the aligned table.
func historyTableArgs(rt Runtime, ns, imageID string) []string {
	return withNS(rt, ns, "history", "--no-trunc", imageID)
}

// wslcImageInspectArgs 构造 wslc 的镜像 inspect argv：wslc 的 --format 只接受
// 固定值 json（不支持 {{json .}} 模板），输出是单行 JSON 数组。
// 显式走 image inspect 而非顶层 inspect，避免镜像与同名容器歧义。
func wslcImageInspectArgs(rt Runtime, ns, imageID string) []string {
	argv := []string{"image", "inspect"}
	argv = append(argv, wslcFormat()...)
	return withNS(rt, ns, append(argv, imageID)...)
}

// loginArgs 构造 login 的 argv；密码由调用方通过 RunStdin 喂给 --password-stdin。
// registry 本身就是主机地址（区别于镜像引用），nerdctl 直接作为 --insecure-registry 的值。
func loginArgs(rt Runtime, registry, username string, insecure bool) []string {
	out := []string{rt.Bin()}
	if insecure && rt == RuntimeNerdctl && registry != "" {
		out = append(out, "--insecure-registry", registry)
	}
	out = append(out, "login", "--password-stdin", "-u", username)
	if insecure && rt == RuntimePodman {
		out = append(out, "--tls-verify=false")
	}
	if registry != "" {
		out = append(out, registry)
	}
	return out
}

func removeImageArgs(rt Runtime, ns, imageID string) []string {
	return withNS(rt, ns, "rmi", imageID)
}

func createArgs(rt Runtime, ns string, o CreateOptions) []string {
	argv := []string{"run", "-d"}
	if o.Interactive {
		argv = append(argv, "-i")
	}
	if o.TTY {
		argv = append(argv, "-t")
	}
	if o.Name != "" {
		argv = append(argv, "--name", o.Name)
	}
	for _, p := range o.Ports {
		v := p.HostPort + ":" + p.ContainerPort
		if p.HostIP != "" {
			v = p.HostIP + ":" + v
		}
		if p.Protocol != "" && p.Protocol != "tcp" {
			v += "/" + p.Protocol
		}
		argv = append(argv, "-p", v)
	}
	if o.Network != "" {
		argv = append(argv, "--network", o.Network)
	}
	for _, v := range o.Volumes {
		argv = append(argv, "-v", v)
	}
	for _, e := range o.Env {
		argv = append(argv, "-e", e)
	}
	// WSLC doesn't support --restart
	if rt != RuntimeWSLC && o.Restart != "" && o.Restart != "no" {
		argv = append(argv, "--restart", o.Restart)
	}
	argv = append(argv, o.Image)
	return withNS(rt, ns, append(argv, o.Command...)...)
}

// detectArgs: command -v 走 shell，两 runner 均支持（见各 runner 的特例处理）。
func detectArgs(rt Runtime) []string {
	return []string{"sh", "-c", "command -v " + rt.Bin()}
}

// wslcFormat returns --format json for WSLC (vs Docker's --format "{{json .}}")
func wslcFormat() []string {
	return []string{"--format", "json"}
}

// posixQuote 供 SSHRunner 把 argv 拼成远端 sh 命令行；LocalRunner 不使用。
func posixQuote(s string) string {
	return "'" + strings.ReplaceAll(s, `'`, `'\''`) + "'"
}

// JoinShellCommand 拼接 argv 为 POSIX shell 命令行。对纯安全字符的段不加引号，保持可读。
func JoinShellCommand(argv []string) string {
	parts := make([]string, len(argv))
	for i, a := range argv {
		if a == "" {
			parts[i] = "''"
			continue
		}
		safe := true
		for _, r := range a {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
				strings.ContainsRune("-._/:={}+", r)) {
				safe = false
				break
			}
		}
		if safe {
			parts[i] = a
		} else {
			parts[i] = posixQuote(a)
		}
	}
	return strings.Join(parts, " ")
}
