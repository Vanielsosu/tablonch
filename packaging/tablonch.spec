Name:           tablonch
Version:        1.1.0
Release:        1%{?dist}
Summary:        Native Gio GUI application launcher for X11 and Wayland

License:        MIT
URL:            https://github.com/Vanielsosu/tablonch
Source0:        %{url}/archive/v%{version}/%{name}-%{version}.tar.gz

BuildRequires:  golang >= 1.24
BuildRequires:  gcc
BuildRequires:  pkgconfig(x11)
BuildRequires:  pkgconfig(xcursor)
BuildRequires:  pkgconfig(xrandr)
BuildRequires:  pkgconfig(xinerama)
BuildRequires:  pkgconfig(xi)
BuildRequires:  pkgconfig(xkbcommon)
BuildRequires:  pkgconfig(xkbcommon-x11)
BuildRequires:  pkgconfig(egl)
BuildRequires:  pkgconfig(glesv2)
BuildRequires:  pkgconfig(wayland-client)
BuildRequires:  pkgconfig(wayland-protocols)

%description
Tablonch is a fast, native GUI application launcher written in Go with Gio.
It supports ranked search across XDG .desktop, Flatpak, Snap, Nix, and AppImage
entries, frecency ranking, category filter chips, Tab completion for $PATH
binaries and man-page flags, inline calculator mode (=), and quick terminal
commands (!).

%prep
%autosetup

%build
export CGO_ENABLED=1
go build -tags novulkan -trimpath \
  -ldflags "-s -w -X main.version=v%{version}" \
  -o %{name} .

%check
go test -tags novulkan ./...

%install
install -Dm755 %{name} %{buildroot}%{_bindir}/%{name}
install -Dm644 LICENSE %{buildroot}%{_licensedir}/%{name}/LICENSE
install -Dm644 README.md %{buildroot}%{_docdir}/%{name}/README.md
install -Dm644 docs/configuration.md %{buildroot}%{_docdir}/%{name}/configuration.md

%files
%license LICENSE
%doc README.md docs/configuration.md
%{_bindir}/%{name}

%changelog
* Fri Jan 01 2027 Vanielsosu - 1.1.0-1
- Add Go 1.24+ compatibility and -tags nosvg fallback
- Extract shared core engine into internal/core
- Add frecency ranking, category filter chips, calculator (=), and terminal (!) modes
