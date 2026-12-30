package smbshare_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 分层是硬规则，靠人眼守不住，所以机械校验。合并成一个仓库、一个模块后，
// 服务层与界面层的边界仍然守在这里：
//  1. 服务层包不许 import viva，也不许 import 界面包（ui/secret/single/cmd/smbshare）；
//  2. 界面包不许 import SMB 库，只许用服务层公开的那几个包；
//  3. 界面只用 share 合同里的符号（deps_test 的 shareContract）；
//  4. 叶子层不得反向依赖 share/priv；
//  5. 非入口包不直接往控制台写；
//  6. 平台差异文件成对；
//  7. mcp 只许标准库。

const mod = "github.com/KiLiMe/smbshare"

// servicePkgs 是服务层包（相对模块根）。
var servicePkgs = []string{"cli", "cmd/smbd", "logbook", "mcp", "paths", "priv", "settings", "share", "smoketest"}

// uiPkgs 是界面层包（相对模块根）。
var uiPkgs = []string{"cmd/smbshare", "secret", "single", "ui"}

// bannedImports 的规则。
var bannedImports = []struct {
	pkg      string   // 命中的 import 路径
	prefixes []string // 规则作用于这些包（模块内相对路径）
	sub      bool     // true 表示连子包一起禁
	why      string
}{
	{"github.com/vivaui/viva", servicePkgs, true, "服务层不得依赖界面库（Viva）"},
	{mod + "/ui", servicePkgs, true, "服务层不得依赖界面层"},
	{mod + "/secret", servicePkgs, true, "服务层不得依赖界面层"},
	{mod + "/single", servicePkgs, true, "服务层不得依赖界面层"},
	{mod + "/cmd/smbshare", servicePkgs, true, "服务层不得依赖界面层"},
	{mod + "/share", []string{"settings"}, true, "配置层不得依赖 share"},
	{mod + "/share", []string{"paths"}, true, "路径层不得依赖 share"},
	{mod + "/share", []string{"logbook"}, true, "日志层不得依赖 share"},
	{mod + "/priv", []string{"paths"}, true, "路径层不得依赖权限层"},
}

// smbLibraries 是界面层不许 import 的包。
var smbLibraries = []string{
	"github.com/3xport/servesmb",
	"github.com/hirochachacha/go-smb2",
}

// uiAllowedServicePkgs 是界面层可以用的服务层包。
var uiAllowedServicePkgs = map[string]bool{
	"share": true, "priv": true, "logbook": true, "settings": true, "paths": true,
}

// shareContract 是界面层允许碰的 share 符号。
var shareContract = []string{
	"New", "Server", "Options", "Status", "Line", "ErrPrivilegedPort",
}

var printing = []*regexp.Regexp{
	regexp.MustCompile(`\b(?:fmt\.Print\w*|print|println)\s*\(`),
	regexp.MustCompile(`\b(?:fmt\.Fprint\w*|print|println)\s*\(\s*(?:os\.)?Std(?:out|err)\b`),
}

type pkg struct {
	path    string
	dir     string
	imports []string
	rel     string // 相对模块根的包路径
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
		if f[0] == mod {
			continue
		}
		p := pkg{path: f[0], dir: f[1], rel: strings.TrimPrefix(f[0], mod+"/")}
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

func in(p string, list []string) bool {
	for _, s := range list {
		if p == s {
			return true
		}
	}
	return false
}

// TestImportDirection 校验包的 import 方向。
func TestImportDirection(t *testing.T) {
	for _, p := range packages(t) {
		for _, imp := range p.imports {
			for _, rule := range bannedImports {
				if !in(p.rel, rule.prefixes) {
					continue
				}
				if imp == rule.pkg || (rule.sub && strings.HasPrefix(imp, rule.pkg+"/")) {
					t.Errorf("%s import 了 %q：%s", p.path, imp, rule.why)
				}
			}
		}
	}
}

// TestUIOnlyUsesPublicServicePackages 校验界面层只许用服务层公开包。
func TestUIOnlyUsesPublicServicePackages(t *testing.T) {
	for _, p := range packages(t) {
		if !in(p.rel, uiPkgs) {
			continue
		}
		for _, imp := range p.imports {
			for _, lib := range smbLibraries {
				if imp == lib || strings.HasPrefix(imp, lib+"/") {
					t.Errorf("%s import 了 %q：界面不得直接依赖 SMB 库，只经 share 的导出类型", p.path, imp)
				}
			}
			if strings.HasPrefix(imp, mod+"/") {
				sub := strings.TrimPrefix(imp, mod+"/")
				if in(sub, uiPkgs) || uiAllowedServicePkgs[sub] {
					continue
				}
				t.Errorf("%s import 了 %q：界面只许用服务层公开的那几个包", p.path, imp)
			}
		}
	}
}

// TestShareContract 校验界面只用合同内的 share 符号。
func TestShareContract(t *testing.T) {
	allowed := map[string]bool{}
	for _, name := range shareContract {
		allowed[name] = true
	}
	used := map[string][]string{}
	re := regexp.MustCompile(`\bshare\.([A-Za-z_][A-Za-z0-9_]*)`)
	for _, p := range packages(t) {
		if !in(p.rel, uiPkgs) {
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

// TestContractCoversWhatUIUses 反向校验：合同里列的符号必须真的被用到。
func TestContractCoversWhatUIUses(t *testing.T) {
	re := regexp.MustCompile(`\bshare\.([A-Za-z_][A-Za-z0-9_]*)`)
	used := map[string]bool{}
	for _, p := range packages(t) {
		if !in(p.rel, uiPkgs) {
			continue
		}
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

// TestNoDirectPrint 校验非入口包不直接往控制台写。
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
						t.Errorf("%s:%d 直接输出 %q：日志一律走回调或调用方传进来的 writer", f, i+1, m)
					}
				}
			}
		}
	}
}

// TestPlatformFilePairs 校验平台差异是成对落地的。
func TestPlatformFilePairs(t *testing.T) {
	checked := 0
	for _, dir := range topDirs(t) {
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

func topDirs(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读仓库根失败：%v", err)
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		switch e.Name() {
		case "cmd", "build", "Scripts":
			continue
		}
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dirs = append(dirs, e.Name())
	}
	return dirs
}

// TestPrintRuleCatchesConsole 校验打印规则本身。
func TestPrintRuleCatchesConsole(t *testing.T) {
	for _, c := range []struct {
		line string
		want bool
	}{
		{`fmt.Printf("%d\n", n)`, true},
		{`fmt.Println("x")`, true},
		{`fmt.Print(err)`, true},
		{`println("x")`, true},
		{`fmt.Fprintln(os.Stderr, err)`, true},
		{`fmt.Fprintf(os.Stdout, "%s", s)`, true},
		{`fmt.Fprintf(&b, "省略 %d 行", n)`, false},
		{`fmt.Fprintf(w, "结论：%s", s)`, false},
		{`b.WriteString("x")`, false},
		{`t.Errorf("x %v", err)`, false},
	} {
		got := false
		for _, re := range printing {
			if re.FindString(c.line) != "" {
				got = true
			}
		}
		if got != c.want {
			t.Errorf("%q：想要 %v，实际 %v", c.line, c.want, got)
		}
	}
}

// TestMCPStaysStandardLibrary 校验协议层不沾本项目的任何包。
func TestMCPStaysStandardLibrary(t *testing.T) {
	const target = mod + "/mcp"
	for _, p := range packages(t) {
		if p.path != target {
			continue
		}
		for _, imp := range p.imports {
			first := strings.SplitN(imp, "/", 2)[0]
			own := strings.HasPrefix(imp, mod)
			external := strings.Contains(first, ".")
			if own || external {
				t.Errorf("%s import 了 %q：协议层只许用标准库，好整个搬走", target, imp)
			}
		}
		return
	}
	t.Fatalf("没有找到 %s：校验无从生效", target)
}
