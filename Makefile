.PHONY: all install uninstall clean

all: build

build:
	go build -o lsa .

install: build
	mkdir -p ~/.local/bin
	cp lsa ~/.local/bin/
	@echo "LSA binary installed to ~/.local/bin/lsa"
	@if [ -x "./install-desktop.sh" ]; then ./install-desktop.sh; fi
	@echo "Installation complete. Ensure ~/.local/bin is in your PATH."

uninstall:
	rm -f ~/.local/bin/lsa
	rm -f ~/.local/share/applications/lsa-apk-handler.desktop
	xdg-mime default "" application/vnd.android.package-archive
	@echo "LSA uninstalled."

clean:
	rm -f lsa
