#!/usr/bin/env bash
# smbshare 构建脚本
#   ./Scripts/build.sh           本机可用的便携目录 build/<os>-<arch>/（界面版 + 无界面版）
#   ./Scripts/build.sh --test    编译前先跑 gofmt -l、go vet、go test -race
#   ./Scripts/build.sh --clean   先删掉 build/ 下的产物再编译（data/ 留着）
#   ./Scripts/build.sh --install 再装到本机（Linux 桌面）：~/.local/opt/smbshare 与菜单项
#
# 只出本机能跑的那一份：mygo 会把 .deb/.rpm/压缩包/安装脚本一起写在产物旁边，
# 那些是发版用的，这里删掉。发版用 go tool mygo build（见 docs/development.md）。
#
# 用 mygo 而不是 go build：图标、版本信息、资源都是 mygo 在打包时注入的，
# go build 带不上，本地跑出来的东西要和发版的一致。
set -euo pipefail

usage() {
    cat <<'EOF'
用法：
  ./Scripts/build.sh           构建到 build/<os>-<arch>/：smbshare（界面）与 smbd（无界面）
                               只留运行要的文件，.deb/.rpm/压缩包/安装脚本删掉
  ./Scripts/build.sh --test    编译前先跑 gofmt -l、go vet 与 go test -race
  ./Scripts/build.sh --clean   先删掉 build/ 下的产物再编译（appicon.png 是源码，留着）
  ./Scripts/build.sh --install 再装到本机（Linux 桌面）：~/.local/opt/smbshare 与菜单项，
                               升级不碰 data/（配置就存在里面）；445 的 setcap 脚本不做

运行时的配置在产物旁的 data/ 里，而 mygo 每次重写整个产物目录：编译前先把它挪到
一边，编译成功失败都挪回来。

平台取自 go env GOOS / GOARCH。
EOF
}

clean=0
test=0
install=0
while [ "$#" -gt 0 ]; do
    case "$1" in
        --clean) clean=1 ;;
        --test) test=1 ;;
        --install) install=1 ;;
        -h | --help)
            usage
            exit 0
            ;;
        *)
            printf '  [ERR] 不认识的参数：%s（用 --help 看用法）\n' "$1" >&2
            exit 2
            ;;
    esac
    shift
done

# 脚本在 Scripts/ 里，仓库是它上面那层，go 与 mygo 都从那里跑。
script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
root=$(dirname -- "$script_dir")
build_dir="$root/build"

if ! command -v go >/dev/null 2>&1; then
    printf '  [ERR] 找不到 go，请先安装 Go 1.27+。\n' >&2
    exit 1
fi
if [ ! -f "$root/mygo.json" ]; then
    printf '  [ERR] 找不到 %s：图标、版本与产物名都在它里面。\n' "$root/mygo.json" >&2
    exit 1
fi

# 版本只有一个来源：mygo.json。awk 而不是 sed | head，pipefail 下写端被 SIGPIPE
# 杀掉会带着整个脚本挂掉。
version=$(awk -F'"' '/"version"[[:space:]]*:/ { print $4; exit }' "$root/mygo.json")

# 问 go，不猜：macOS 上自然得到 build/darwin-arm64/。
goos=$(go env GOOS)
goarch=$(go env GOARCH)
platform="$goos/$goarch"
out_dir="$build_dir/$goos-$goarch"

# 产物里唯一不可再生的是运行时的 data/（配置就那一份），而 mygo 每次重写整个输出
# 目录。编译前挪到 build/ 下（同一文件系统，mv 只是改目录项），装回交给 trap：编译
# 失败、被 Ctrl-C 也会装回去。
keep_dir=''
if [ -d "$out_dir/data" ]; then
    mkdir -p -- "$build_dir"
    keep_dir=$(mktemp -d -- "$build_dir/.data-keep.XXXXXX")
    mv -- "$out_dir/data" "$keep_dir/data"
fi
restore_data() {
    [ -n "$keep_dir" ] || return 0
    if [ -e "$out_dir/data" ]; then
        # 不该发生：这次构建自己生成了 data/。两不让，报出来交给人看。
        printf '  [ERR] %s 已存在，没敢覆盖；你的配置在 %s/data\n' \
            "$out_dir/data" "$keep_dir" >&2
        return 1
    fi
    mkdir -p -- "$out_dir"   # 编译可能连输出目录都没建出来
    mv -- "$keep_dir/data" "$out_dir/data"
    rmdir -- "$keep_dir"
    keep_dir=''
    printf '  [OK] 保住了 %s（构建会重写整个目录，配置不能跟着没）\n' "$out_dir/data"
}
trap restore_data EXIT
# Ctrl-C / kill 时也走 EXIT：只靠 EXIT 不够，一个没接住的信号会把 trap 一起带走。
trap 'exit 130' INT TERM

if [ "$clean" -eq 1 ] && [ -d "$build_dir" ]; then
    # 不能整个 rm -rf：appicon.png 是 /go:embed 的源文件，不是产物（.gitignore 那句
    # !/build/appicon.png 说的就是这件事）。build/ 下的其它东西才是能删的；备份的
    # data/ 在 .data-keep.* 里，通配不匹点开头，不会被这道清掉。
    for entry in "$build_dir"/*; do
        [ -e "$entry" ] || continue
        case "$(basename -- "$entry")" in
            appicon.png) continue ;;
        esac
        rm -rf -- "$entry"
    done
fi

cd -- "$root"

if [ "$test" -eq 1 ]; then
    # CI 第一道门是 gofmt，只查 git 跟踪的文件。
    unformatted=$(git ls-files -z -- '*.go' | xargs -0 gofmt -l)
    if [ -n "$unformatted" ]; then
        printf '  [ERR] 需要 gofmt：\n%s\n' "$unformatted" >&2
        exit 1
    fi
    go vet ./... || {
        printf '  [ERR] go vet 失败。\n' >&2
        exit 1
    }
    go test -race ./... || {
        printf '  [ERR] 测试失败。\n' >&2
        exit 1
    }
fi

# 正在跑的实例占着输出文件，Linux 拒绝原地写（ETXTBSY）；顺带也提醒打不开窗口。
# macOS 没有 /proc 且允许替换运行中的二进制，所以这个检查只在能查的地方做。
if [ -d /proc ]; then
    pids=''
    for name in smbshare smbd; do
        # root 由 BASH_SOURCE 得到，本来就是绝对路径，不用 cd 去解析
        # （--clean 之后目录还不存在，cd 失败会被 set -e 掐死）。
        exe_real="$out_dir/$name"
        for link in /proc/[0-9]*/exe; do
            [ -L "$link" ] || continue
            target_link=$(readlink -- "$link" 2>/dev/null) || continue
            if [ "$target_link" = "$exe_real" ]; then
                pid=${link#/proc/}
                pid=${pid%/exe}
                pids="${pids:+$pids, }$pid"
            fi
        done
    done
    if [ -n "$pids" ]; then
        printf '  [ERR] 正在运行的 smbshare/smbd（PID %s）占着输出文件：先关掉再编译。\n' "$pids" >&2
        exit 1
    fi
fi

# mygo 自己按 mygo.json 的 out 写 build/<os>-<arch>/，不另设暂存目录，
# 产物与 .mygo-files 才对得上。
go tool mygo build -platform "$platform" -skip-installer -skip-dmg || {
    printf '  [ERR] 编译失败。\n' >&2
    exit 1
}

# 发版要的东西由 go tool mygo build 出；本地只留应用本身（.mygo-files 列的那几个）。
(
    cd -- "$out_dir" || exit 0
    rm -f -- ./*.deb ./*.rpm ./*.tar.gz ./PKGBUILD ./install.sh
    for png in ./*-[0-9]*x[0-9]*.png; do
        [ -e "$png" ] && rm -f -- "$png"
    done
)

# 无界面版放在同一个目录：便携规则是「配置在可执行文件旁边的 data/」，
# 两个程序同目录就共用一份配置——界面里存的参数，smbd 直接读得到。
# smbd 在服务层那个仓库里（KiLiMe/smbshare-api），不在这棵树里：按包路径直接编，
# 靠 go.mod 的 replace 指到本地，和界面版用的是同一份服务层代码。
go build -o "$out_dir/smbd" github.com/KiLiMe/smbshare-api/cmd/smbd || {
    printf '  [ERR] 编译 smbd 失败。\n' >&2
    exit 1
}

for name in smbshare smbd; do
    bytes=$(wc -c <"$out_dir/$name" | tr -d ' ')
    printf '  [OK] %s v%s (%d MB)\n' "$out_dir/$name" "$version" "$((bytes / 1048576))"
done

# --install 把这个构建放到 Linux 桌面本来就放应用的地方：~/.local/opt 下一个目录，
# 加一个菜单项。不写 /usr/bin、不 sudo：装在自己家里，升级重跑一次就是。
if [ "$install" -eq 1 ]; then
    # macOS 出的是签名 .app、Windows 是安装器，都不是「一个目录加一个二进制」，
    # 所以这条路只对 Linux 桌面成立。
    if [ "$goos" != linux ]; then
        printf '  [ERR] --install 只装 Linux 桌面（macOS 出 .app，Windows 出安装器）。\n' >&2
        exit 1
    fi
    app_dir="$HOME/.local/opt/smbshare"
    menu_dir="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
    manifest="$out_dir/.mygo-files"
    if [ ! -f "$manifest" ]; then
        printf '  [ERR] 找不到 %s：安装清单由 mygo 写在产物旁边。\n' "$manifest" >&2
        exit 1
    fi
    mkdir -p -- "$app_dir" "$menu_dir"
    # 清单说的就是 mygo 认为属于这个应用的文件，照它拷：既不会漏一个资源，也不会
    # 把发版用的包一起带过去。data/ 与菜单项另有讲究，见下面两段。
    while IFS= read -r entry; do
        case "$entry" in
            '' | data | smbshare.desktop) continue ;;
        esac
        [ -e "$out_dir/$entry" ] || continue
        # 先写 .new 再改名覆盖：正在跑的 smbshare 占着旧的二进制，Linux 拒绝原地
        # 写（ETXTBSY），换个名字重指则永远允许。
        cp -f -- "$out_dir/$entry" "$app_dir/$entry.new"
        mv -f -- "$app_dir/$entry.new" "$app_dir/$entry"
    done <"$manifest"
    # smbd 由本脚本编译，不在清单里；它必须与 smbshare 同目录——便携规则是「配置在
    # 可执行文件旁的 data/」，同目录才共用界面里存的那份参数。
    cp -f -- "$out_dir/smbd" "$app_dir/smbd.new"
    mv -f -- "$app_dir/smbd.new" "$app_dir/smbd"
    # data/ 就是便携那份配置，只在缺席时建出来，绝不覆盖：升级不能把参数弄没。
    if [ ! -d "$app_dir/data" ]; then
        mkdir -p -- "$app_dir/data"
        if [ -f "$out_dir/data/README.txt" ]; then
            cp -f -- "$out_dir/data/README.txt" "$app_dir/data/README.txt"
        fi
    fi
    # mygo 写的菜单项按名字调程序，只有站在那个目录里才解析得到；装好的这份写死
    # 绝对路径，从菜单点开时既不依赖 PATH 也不依赖工作目录。
    sed -e "s|^Exec=.*|Exec=\"$app_dir/smbshare\"|" \
        -e "s|^Icon=.*|Icon=$app_dir/smbshare.png|" \
        -- "$out_dir/smbshare.desktop" >"$app_dir/smbshare.desktop"
    cp -f -- "$app_dir/smbshare.desktop" "$menu_dir/smbshare.desktop"
    # 菜单有缓存，不刷这一次，新条目可能要等下次登录才出现。
    if command -v update-desktop-database >/dev/null 2>&1; then
        update-desktop-database "$menu_dir" >/dev/null 2>&1 || true
    fi
    printf '  [OK] 已装 v%s 到 %s（菜单项 %s）\n' "$version" "$app_dir" "$menu_dir/smbshare.desktop"
    # 445 要 CAP_NET_BIND_SERVICE，这属于放权，脚本不替人做：装上的是另一份文件，
    # 之前给 build/ 里那个二进制 setcap 的能力不会跟过来。
    printf '  [HINT] 监听 445 需要：pkexec setcap cap_net_bind_service=+ep %s\n' "$app_dir/smbshare"
    printf '  [HINT] 带这个能力时文件选择框走不到门户（docs/file-chooser.md）。\n'
fi
