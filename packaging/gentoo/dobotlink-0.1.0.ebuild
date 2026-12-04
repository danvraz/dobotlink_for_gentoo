# Copyright 2026 Gentoo Authors
# Distributed under the terms of the GNU General Public License v2

EAPI=8

inherit go-module

DESCRIPTION="DobotLink hardware bridge and CAD blueprint monitor for Dobot robotic arms"
HOMEPAGE="https://github.com/danvraz/dobotlink_for_gentoo https://github.com/shiv207/dobotlink"
SRC_URI="https://github.com/danvraz/dobotlink_for_gentoo/archive/v${PV}.tar.gz -> ${P}.tar.gz"

LICENSE="MIT"
SLOT="0"
KEYWORDS="~amd64 ~arm64"   # <-- verify/stabilize for your architecture
IUSE=""

DEPEND="dev-lang/go"
RDEPEND=""

# Module path from go.mod: module dobotlink-linux
GO_PACKAGE_NAMES=( "dobotlink-linux/cmd/dobotlink" )

src_install() {
    go-module_src_install

    # OpenRC service (Gentoo default init)
    newinitd "${FILESDIR}/dobotlink.openrc" dobotlink
    newconfd "${FILESDIR}/dobotlink.confd" dobotlink

    # systemd user unit (for Gentoo systemd desktop profiles)
    insinto /usr/lib/systemd/user
    doins "${S}/packaging/systemd/dobotlink-linux.service"

    dodoc README.md
    docinto packaging/gentoo
    dodoc packaging/gentoo/README.md
}

pkg_postinst() {
    elog "DobotLink bridge installed."
    elog "Add your user to the uucp group to access Dobot serial nodes:"
    elog "  gpasswd -a \${USER} uucp"
    elog "Review and install the udev rule from packaging/udev/99-dobotlink.rules.example"
    elog "To command joints from the digital twin, start with --initialization-writes."
    elog "OpenRC: rc-update add dobotlink default ; rc-service dobotlink start"
    elog "Edit /etc/conf.d/dobotlink and set DOBOTLINK_OPTS (e.g. --initialization-writes --port /dev/ttyUSB0)."
}
