package ui_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 本仓库是「界面层」：它站在 smbshare-api 之上，只知道服务层答应给它的那些符号。
// 三个方向要机械守住（见 AGENTS.md 约定 1、6、7）：
//
//  1. 界面不沾 SMB 库——协议细节属于服务层，界面一旦 import 就会绕过回调自己起服务；
//  2. 界面只用 share 合同里那几个符号——用多了说明它开始读服务层的内部状态；
//  3. 平台差异成对落地。

// smbLibraries 是界面层不许 import 的包。
var smbLibraries = []string{
	"github.com/3xport/servesmb",
	"github.com/hirochachacha/go-smb2",
}

// shareContract 是界面层允许碰的 share 符号，全部来自这一份合同：
// 构造服务、启停、读状态、读日志行、认「端口要提权」这个错误。
// 想加一个？先想清楚它是不是该由服务层自己处理完再给界面。
var shareContract = []string{
	"New",
	"Server",
	"Options",
	"Status",
	"Line",
	"ErrPrivilegedPort",
}

// printing 是往控制台写的两种写法。
var printing = []*regexp.Regexp{
	regexp.MustCompile(`\b(?:fmt\.Print\w*|print|println)\s*\(`),
	regexp.MustCompile(`\b(?:fmt\.Fprint\w*|print|println)\s*\(\s*(?:os\.)?Std(?:out|err)\b`),
}

// pkg 是 go list 列出的一个包。
type pkg struct {
	path    string
	dir     string
	imports []string
}

func packages(t *testing.T) []pkg {
	t.Helper()
	out, err := exec.Command("go", "list",
		"-f", `{{.ImportPath}}|{{.Dir}}|{{join .Imports ","}}`, "./...").CombinedOutput()
	if err != nil {
		t.Fatalf("go list 失败：%v\n%s", err, out)
	}
	var pkgs []pkg
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.SplitN(line, "|", 3)
		if len(f) != 3 {
			t.Fatalf("go list 输出无法解析：%q", line)
		}
		p := pkg{path: f[0], dir: f[1]}
		if f[2] != "" {
			p.imports = strings.Split(f[2], ",")
		}
		pkgs = append(pkgs, p)
	}
	if len(pkgs) == 0 {
		t.Fatal("没有列出任何包：校验规则无从生效")
	}
	return pkgs
}

// TestNoSMBLibrary 校验界面层不直接依赖 SMB 库。
func TestNoSMBLibrary(t *testing.T) {
	const api = "github.com/KiLiMe/smbshare-api"
	for _, p := range packages(t) {
		for _, imp := range p.imports {
			for _, lib := range smbLibraries {
				if imp == lib || strings.HasPrefix(imp, lib+"/") {
					t.Errorf("%s import 了 %q：界面不得直接依赖 SMB 库，只经 share 的导出类型", p.path, imp)
				}
			}
			// 服务层的实现细节也不许越过：界面只能到公开包这一层。
			if strings.HasPrefix(imp, api+"/") {
				sub := strings.TrimPrefix(imp, api+"/")
				if sub != "share" && sub != "priv" && sub != "logbook" &&
					sub != "settings" && sub != "paths" {
					t.Errorf("%s import 了 %q：界面只许用服务层公开的那几个包", p.path, imp)
				}
			}
		}
	}
}

// TestShareContract 校验界面只用合同内的 share 符号。
//
// 这条是「界面开始抄服务层字段」的报警器：出现合同外的符号，说明有人在界面里
// 自己维护了一份服务状态，服务被外部停掉时显示就会走样。
func TestShareContract(t *testing.T) {
	allowed := map[string]bool{}
	for _, name := range shareContract {
		allowed[name] = true
	}
	used := map[string][]string{}
	re := regexp.MustCompile(`\bshare\.([A-Za-z_][A-Za-z0-9_]*)`)
	for _, p := range packages(t) {
		files, err := filepath.Glob(filepath.Join(p.dir, "*.go"))
		if err != nil {
			t.Fatalf("列 %s 失败：%v", p.dir, err)
		}
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatalf("读 %s 失败：%v", f, err)
			}
			for _, m := range re.FindAllStringSubmatch(string(src), -1) {
				used[m[1]] = append(used[m[1]], filepath.Base(f))
			}
		}
	}
	if len(used) == 0 {
		t.Fatal("没有找到任何 share.* 引用：合同校验无从生效")
	}
	var extra []string
	for name, where := range used {
		if !allowed[name] {
			sort.Strings(where)
			extra = append(extra, name+"（"+strings.Join(uniq(where), ", ")+"）")
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		t.Errorf("界面引用了合同外的 share 符号%s：要么在服务层处理完再给界面，要么把合同加宽并写明理由",
			strings.Join(extra, "、"))
	}
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// TestNoDirectPrint 校验非入口包不直接往控制台写：界面版的输出走日志面板，
// 终端里的输出由 cmd/smbd 负责。
func TestNoDirectPrint(t *testing.T) {
	for _, p := range packages(t) {
		if strings.Contains(p.path, "/cmd/") {
			continue
		}
		files, err := filepath.Glob(filepath.Join(p.dir, "*.go"))
		if err != nil {
			t.Fatalf("列 %s 失败：%v", p.dir, err)
		}
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatalf("读 %s 失败：%v", f, err)
			}
			for i, line := range strings.Split(string(src), "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "//") {
					continue
				}
				for _, re := range printing {
					if m := re.FindString(line); m != "" {
						t.Errorf("%s:%d 直接输出 %q：界面里的消息进日志面板", f, i+1, m)
					}
				}
			}
		}
	}
}

// TestPlatformFilePairs 校验平台差异是成对落地的。
func TestPlatformFilePairs(t *testing.T) {
	checked := 0
	for _, dir := range []string{"ui", "secret", "single"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("读 %s 失败：%v", dir, err)
		}
		present := map[string]bool{}
		for _, e := range entries {
			present[e.Name()] = true
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || strings.HasSuffix(name, "_test.go") {
				continue
			}
			var twin string
			switch {
			case strings.HasSuffix(name, "_linux.go"):
				twin = strings.TrimSuffix(name, "_linux.go") + "_other.go"
			case strings.HasSuffix(name, "_other.go"):
				twin = strings.TrimSuffix(name, "_other.go") + "_linux.go"
			default:
				continue
			}
			checked++
			if !present[twin] {
				t.Errorf("%s 缺少配对的 %s：平台差异要两个平台都落地", filepath.Join(dir, name), twin)
			}
		}
	}
	if checked == 0 {
		t.Fatal("没有找到任何平台后缀文件：校验规则无从生效")
	}
}

// TestContractCoversWhatUIUses 反向校验：合同里列的符号必须真的被用到，
// 否则合同是过期文档，加宽它的人会以为「反正没人用」。
func TestContractCoversWhatUIUses(t *testing.T) {
	re := regexp.MustCompile(`\bshare\.([A-Za-z_][A-Za-z0-9_]*)`)
	used := map[string]bool{}
	for _, p := range packages(t) {
		files, _ := filepath.Glob(filepath.Join(p.dir, "*.go"))
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatalf("读 %s 失败：%v", f, err)
			}
			for _, m := range re.FindAllStringSubmatch(string(src), -1) {
				used[m[1]] = true
			}
		}
	}
	for _, name := range shareContract {
		if !used[name] {
			t.Errorf("合同里列了 share.%s，界面却没用到：删掉它，别让合同长成文档", name)
		}
	}
}

// TestServesmbReplaceMatches 校验两个仓库对 servesmb 的 fork 版本一致。
//
// replace 只对「主模块」生效：界面这一份 go.mod 不写同一条，就会退回收到了上游原版，
// 症状是编译报 ServeConn/NewConnectionHandler 之类「服务层用到的符号不存在」。
// 两处版本漂了以后很难看出来源，所以机械比。
func TestServesmbReplaceMatches(t *testing.T) {
	const mod = "github.com/3xport/servesmb"
	mine := replaceTarget(t, "go.mod", mod)
	if mine == "" {
		t.Fatalf("本仓 go.mod 缺少 replace %s：没有它就会用上游原版，fork 的补丁全丢", mod)
	}
	// 本地开发时服务层就在隔壁；单独 clone 本仓时没有那个目录，跳过比对。
	sibling := filepath.Join("..", "smbshare-api", "go.mod")
	if _, err := os.Stat(sibling); err != nil {
		t.Skipf("没有 %s：单独 clone 时无法比对，跳过", sibling)
	}
	theirs := replaceTarget(t, sibling, mod)
	if theirs != mine {
		t.Errorf("两处 replace %s 不一致：本仓 %q，服务层 %q", mod, mine, theirs)
	}
}

// replaceTarget 从 go.mod 里取 `replace <mod> =>` 的目标。
func replaceTarget(t *testing.T, path, mod string) string {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败：%v", path, err)
	}
	re := regexp.MustCompile(`(?m)^replace\s+` + regexp.QuoteMeta(mod) + `\s+=>\s+(\S+)`)
	if m := re.FindStringSubmatch(string(src)); m != nil {
		return m[1]
	}
	return ""
}
