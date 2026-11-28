#!/usr/bin/env bash
# Install the official Paper AppImage into the current user's desktop session.
set -euo pipefail

if [[ $(uname -s) != Linux ]]; then
  echo 'Run build.sh on Intel macOS.' >&2
  exit 1
fi

case $(uname -m) in
  x86_64) arch=x64 ;;
  aarch64) arch=arm64 ;;
  *) echo 'Paper Desktop requires x86-64 or ARM64.' >&2; exit 1 ;;
esac

for tool in curl flock pgrep sha256sum xdg-mime; do
  command -v "$tool" >/dev/null || { echo "Missing required tool: $tool" >&2; exit 1; }
done

data_home=${XDG_DATA_HOME:-$HOME/.local/share}
app_dir=$data_home/paper-intel
desktop_dir=$data_home/applications
desktop_file=paper-intel.desktop

mkdir -p "$app_dir" "$desktop_dir"
exec 9>"$app_dir/install.lock"
flock 9

stage=$(mktemp -d "$app_dir/.install.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
curl -fsSL --retry 2 "https://download.paper.design/linux/appImage/$arch" -o "$stage/Paper.AppImage"
checksum=$(sha256sum < "$stage/Paper.AppImage")
release=${checksum%% *}
previous=$(readlink "$app_dir/current" || true)

if [[ $previous != "$release" ]]; then
  if [[ -n $previous ]] && pgrep -u "$UID" -x paper-desktop >/dev/null; then
    echo 'Close Paper Desktop before updating it.' >&2
    exit 1
  fi

  if [[ ! -d $app_dir/$release ]]; then
    chmod u+x "$stage/Paper.AppImage"
    (cd "$stage" && ./Paper.AppImage --appimage-extract >/dev/null)
    test -x "$stage/squashfs-root/paper-desktop"
    mv -T "$stage/squashfs-root" "$app_dir/$release"
  fi

  ln -s "$release" "$stage/current"
  mv -Tf "$stage/current" "$app_dir/current"
fi

# xdg-open's generic handler uses the first Exec word as-is, including any quotes.
# Quote the path only when the desktop entry syntax requires it.
executable=$app_dir/current/paper-desktop
if [[ ! $executable =~ ^[[:alnum:]_./+-]+$ ]]; then
  executable=${executable//\\/\\\\\\\\}
  executable=${executable//\"/\\\\\"}
  executable=${executable//\$/\\\\\$}
  executable=${executable//\`/\\\\\`}
  executable=${executable//%/%%}
  executable="\"$executable\""
fi
icon=$app_dir/current/paper-desktop.png
icon=${icon//\\/\\\\}

cat > "$stage/$desktop_file" <<EOF
[Desktop Entry]
Type=Application
Name=Paper
Comment=Paper Desktop
Exec=$executable %U
Icon=$icon
Terminal=false
StartupWMClass=Paper
MimeType=x-scheme-handler/paper;
Categories=Graphics;
EOF

install -m 644 "$stage/$desktop_file" "$desktop_dir/$desktop_file"
if command -v update-desktop-database >/dev/null; then
  update-desktop-database "$desktop_dir"
fi
xdg-mime default "$desktop_file" x-scheme-handler/paper

if [[ $previous != "$release" && $previous =~ ^[a-f0-9]{64}$ ]]; then
  rm -rf -- "$app_dir/$previous"
fi

echo 'Paper Desktop is installed. Open Paper from your app menu.'
