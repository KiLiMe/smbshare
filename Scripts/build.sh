#!/usr/bin/env bash
# smbshare 构建脚本（界面用 Viva 打包）
#   ./Scripts/build.sh           本机可用的便携目录 build/<os>-<arch>/（smbshare + smbd）
#   ./Scripts/build.sh --test    编译前先跑 gofmt -l、go vet 与 go test -race
#   ./Scripts/build.sh --clean   先删掉 build/ 下的产物再编译（data/ 留着）
#   ./Scripts/build.sh --install 再装到本机（Linux 桌面）：~/.local/opt/smbshare 与菜单项
#
# 界面走 go tool viva build（版本、图标、资源按 viva.toml 与 cmd/smbshare/appicon.png），
# 再把同仓库的 ./cmd/smbd 编进同一目录：便携规则是「配置在可执行文件旁的 data/」，
# 两个程序同目录才共用一份配置。
#
# 平台取自 go env GOOS / GOARCH。Linux 默认 XCB 后端，可设 SMBSHARE_LINUX_BACKEND=gtk
# 改用 GTK 3 的 Wayland/X11 外壳。
set -euo pipefail

usage() {
    cat <<'EOF'
用法：
  ./Scripts/build.sh           构建到 build/<os>-<arch>/：smbshare（界面）与 smbd（无界面）
  ./Scripts/build.sh --test    编译前先跑 gofmt -l、go vet 与 go test -race
  ./Scripts/build.sh --clean   先删掉 build/ 下的产物再编译（data/ 留着）
  ./Scripts/build.sh --install 再装到本机（Linux 桌面）：~/.local/opt/smbshare 与菜单项

运行时的配置在产物旁的 data/ 里：构建前把它挪到一边，编译成功失败都挪回来。

平台取自 go env GOOS / GOARCH。Linux 上可用 SMBSHARE_LINUX_BACKEND=gtk 或 xcb。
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

# 脚本在 Scripts/ 里，仓库是它上面那层，go 与 viva 都从那里跑。
script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
root=$(dirname -- "$script_dir")
build_dir="$root/build"

if ! command -v go >/dev/null 2>&1; then
    printf '  [ERR] 找不到 go，请先安装 Go 1.27+。\n' >&2
    exit 1
fi
if [ ! -f "$root/viva.toml" ]; then
    printf '  [ERR] 找不到 %s：图标、版本与产物名都在它里面。\n' "$root/viva.toml" >&2
    exit 1
fi

version=$(awk '
    /^\[/ { inapp = ($0 == "[app]") ; next }
    inapp && /^[[:space:]]*version[[:space:]]*=/ {
        line = $0
        sub(/^[^"]*"/, "", line)
        sub(/".*$/, "", line)
        print line
        exit
    }
' "$root/viva.toml")

goos=$(go env GOOS)
goarch=$(go env GOARCH)
out_dir="$build_dir/$goos-$goarch"
exe="$out_dir/smbshare"
smbd_exe="$out_dir/smbd"
if [ "$goos" = "windows" ]; then
    exe="$exe.exe"
    smbd_exe="$smbd_exe.exe"
fi

# 产物里唯一不可再生的是运行时的 data/（配置就那一份）：构建前挪到 build/ 下
# 的隐藏目录（同一文件系统，mv 只是改目录项），装回交给 trap。
keep_dir=''
if [ -d "$out_dir/data" ]; then
    mkdir -p -- "$build_dir"
    keep_dir=$(mktemp -d -- "$build_dir/.data-keep.XXXXXX")
    mv -- "$out_dir/data" "$keep_dir/data"
fi
restore_data() {
    [ -n "$keep_dir" ] || return 0
    if [ -e "$out_dir/data" ]; then
        printf '  [ERR] %s 已存在，没敢覆盖；你的配置在 %s/data\n' \
            "$out_dir/data" "$keep_dir" >&2
        return 1
    fi
    mkdir -p -- "$out_dir"
    mv -- "$keep_dir/data" "$out_dir/data"
    rmdir -- "$keep_dir"
    keep_dir=''
    printf '  [OK] 保住了 %s（你的配置还在）\n' "$out_dir/data"
}
trap restore_data EXIT
trap 'exit 130' INT TERM

if [ "$clean" -eq 1 ] && [ -d "$build_dir" ]; then
    # 备份的 data/ 在 .data-keep.* 里，通配不匹点开头，不会被这道清掉。
    for entry in "$build_dir"/*; do
        [ -e "$entry" ] || continue
        rm -rf -- "$entry"
    done
fi

cd -- "$root"

if [ "$test" -eq 1 ]; then
    # CI 第一道门是 gofmt，只查 git 跟踪且工作区里还在的文件。
    unformatted=$(git ls-files -z -- '*.go' | while IFS= read -r -d '' file; do
        [ -f "$file" ] && gofmt -l "$file"
    done)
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
if [ -d /proc ]; then
    pids=''
    for name in smbshare smbd; do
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

build_flags=()
if [ "$goos" = linux ]; then
    backend=${SMBSHARE_LINUX_BACKEND:-xcb}
    if [ "$backend" = auto ]; then backend=xcb; fi
    case "$backend" in
        gtk) build_flags=(-tags vivagtk) ;;
        xcb) ;;
        *)
            printf '  [ERR] SMBSHARE_LINUX_BACKEND 只支持 xcb、gtk（或 auto）。\n' >&2
            exit 2
            ;;
    esac
    printf '  [INFO] Linux 窗口后端：%s\n' "$backend"
fi

mkdir -p -- "$out_dir"
go tool viva build "${build_flags[@]}" --target "$goos" --arch "$goarch" -o "$exe" || {
    printf '  [ERR] 编译界面失败。\n' >&2
    exit 1
}

# 无界面版放在同一个目录：便携规则是「配置在可执行文件旁边的 data/」，
# 两个程序同目录就共用一份配置——界面里存的参数，smbd 直接读得到。
go build -o "$smbd_exe" ./cmd/smbd || {
    printf '  [ERR] 编译 smbd 失败。\n' >&2
    exit 1
}

for path in "$exe" "$smbd_exe"; do
    bytes=$(wc -c <"$path" | tr -d ' ')
    printf '  [OK] %s v%s (%d MB)\n' "$path" "$version" "$((bytes / 1048576))"
done

# --install 把这个构建放到 Linux 桌面本来就放应用的地方：~/.local/opt 下一个目录，
# 加一个菜单项。不写 /usr/bin、不 sudo：装在自己家里，升级重跑一次就是。
if [ "$install" -eq 1 ]; then
    if [ "$goos" != linux ]; then
        printf '  [ERR] --install 只装 Linux 桌面（macOS 出 .app，Windows 出安装器）。\n' >&2
        exit 1
    fi
    app_dir="$HOME/.local/opt/smbshare"
    menu_dir="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
    mkdir -p -- "$app_dir" "$menu_dir"
    # 先写 .new 再改名覆盖：正在跑的 smbshare 占着旧的二进制，Linux 拒绝原地
    # 写（ETXTBSY），换个名字重指则永远允许。
    for pair in "smbshare:$exe" "smbd:$smbd_exe"; do
        name=${pair%%:*}
        src=${pair#*:}
        cp -f -- "$src" "$app_dir/$name.new"
        mv -f -- "$app_dir/$name.new" "$app_dir/$name"
    done
    cp -f -- "$root/cmd/smbshare/appicon.png" "$app_dir/smbshare.png"
    # data/ 就是便携那份配置，只在缺席时建出来，绝不覆盖：升级不能把参数弄没。
    if [ ! -d "$app_dir/data" ]; then
        mkdir -p -- "$app_dir/data"
    fi
    # 菜单项写绝对路径：从菜单点开时既不依赖 PATH 也不依赖工作目录。
    # Wayland 下 Viva 用 viva.toml 的 app id 作 xdg_toplevel app_id，菜单文件名与
    # StartupWMClass 都用同一个 id，KDE 才认得出窗口属于这个条目。
    desktop_file="$menu_dir/com.kilime.smbshare.desktop"
    cat >"$desktop_file.new" <<EOF
[Desktop Entry]
Type=Application
Name=smbshare
Name[zh_CN]=SMB 共享
Comment=把一个本地目录通过 SMB2/3 共享出去
Comment[zh_CN]=把一个本地目录通过 SMB2/3 共享出去
Exec="$app_dir/smbshare"
Icon=$app_dir/smbshare.png
Terminal=false
Categories=Utility;Network;
StartupWMClass=com.kilime.smbshare
EOF
    chmod 644 "$desktop_file.new"
    mv -f -- "$desktop_file.new" "$desktop_file"
    rm -f -- "$menu_dir/smbshare.desktop"
    if command -v update-desktop-database >/dev/null 2>&1; then
        update-desktop-database "$menu_dir" >/dev/null 2>&1 || true
    fi
    if command -v kbuildsycoca6 >/dev/null 2>&1; then
        kbuildsycoca6 --noincremental >/dev/null 2>&1 || true
    elif command -v kbuildsycoca5 >/dev/null 2>&1; then
        kbuildsycoca5 --noincremental >/dev/null 2>&1 || true
    fi
    printf '  [OK] 已装 v%s 到 %s（菜单项 %s）\n' "$version" "$app_dir" "$desktop_file"
    # 445 要 CAP_NET_BIND_SERVICE，这属于放权，脚本不替人做。
    printf '  [HINT] 监听 445 需要：pkexec setcap cap_net_bind_service=+ep %s\n' "$app_dir/smbshare"
    printf '  [HINT] 带这个能力时：进程 non-dumpable，文件选择框会避开 XDG 门户走 zenity/kdialog（docs/file-chooser.md）。\n'
fi
