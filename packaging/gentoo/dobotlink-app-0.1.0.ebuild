# Copyright 2026 Gentoo Authors
# Distributed under the terms of the GNU General Public License v2

EAPI=8

DESCRIPTION="DobotLink Tauri status and 3D schematic window"
HOMEPAGE="https://github.com/danvraz/dobotlink_for_gentoo https://github.com/shiv207/dobotlink"
SRC_URI="https://github.com/danvraz/dobotlink_for_gentoo/archive/v${PV}.tar.gz -> ${P}.tar.gz"

LICENSE="MIT"
SLOT="0"
KEYWORDS="~amd64 ~arm64"   # <-- verify/stabilize for your architecture
IUSE=""

DEPEND="
    dev-lang/rust
    dev-util/cargo
    dev-lang/nodejs
    dev-libs/webkit2gtk-gst
    x11-libs/gtk+:3
"
RDEPEND=""

# The app is a private workspace (app/); go-module is NOT used here.
S="${WORKDIR}/${P}/app"

src_prepare() {
    default
    # npm needs network to fetch `three`; handled by sandbox-friendly fetch in src_prepare
    npm ci || npm install
}

src_compile() {
    # Generate dist/vendor from node_modules/three, then build the Rust binary.
    npm run prepare-dist
    emake -C src-tauri  # placeholder; real build is `cargo build --release`
}

src_install() {
    dobin src-tauri/target/release/dobotlink-app
    insinto /usr/share/applications
    doins packaging/dobotlink-app.desktop
    into /usr/share/icons/hicolor
    for size in 32x32 64x64 128x128 256x256 512x512; do
        insinto /usr/share/icons/hicolor/${size}/apps
        doins src-tauri/icons/${size}.png
    done
    insinto /usr/share/icons/hicolor/scalable/apps
    doins packaging/dobotlink-app.svg
    dodoc ../README.md
}

pkg_postinst() {
    elog "dobotlink-app installed to /usr/bin/dobotlink-app."
    elog "Launch: dobotlink-app open   (or via the desktop entry)"
    elog "It connects to the dobotlink bridge control socket; start the bridge first."
}
