package main

func printBrowserHelp(command string) {
	printHelp(func(h *helpPage) {
		switch command {
		case "run":
			h.line(h.cmd("zinc run") + h.dim(" [options] <target> [args...]"))
			h.line("Launch a browser. Zinc downloads missing Chrome or Firefox builds.")
			h.section("Examples", "")
			h.example("run", "chrome@stable https://example.com")
			h.example("run", "-c firefox@esr http://localhost:3000")
			h.example("run", "edge@system https://example.com")
			h.section("Options", "before the target")
			h.row("-c, --cache", "", "Only use a previously downloaded build")
			h.section("Browser arguments", "after the target")
			h.line("  Zinc passes extra arguments to the browser.")
			h.line("  Safari accepts HTTP(S) URLs or " + h.flag("--version") + " only.")
			h.buildTargets()
			h.row("Installed", "", "chrome@system, chromium@system, edge@system")
			h.row("", "", "safari@system, safari@preview "+h.dim("(macOS)"))
		case "install":
			h.line(h.cmd("zinc install") + h.dim(" <target>"))
			h.line("Download a browser to ~/.zinc/cache and print its executable path.")
			h.section("Examples", "")
			h.example("install", "chrome@stable")
			h.example("install", "firefox@esr")
			h.example("install", "155.0.8059.84")
			h.buildTargets()
		case "list":
			h.line(h.cmd("zinc list") + h.dim(" [prefix | browser[@prefix]]"))
			h.line("List available builds or detect a locally installed browser.")
			h.section("Examples", "")
			h.example("list", "155")
			h.example("list", "firefox@140")
			h.example("list", "chrome@stable")
			h.example("list", "edge")
			h.section("Filters", "")
			h.row("Browser", "", "chrome (default), firefox")
			h.row("Version prefix", "", "155, chrome@155.0, firefox@140")
			h.row("Channel", "", "chrome@beta, firefox@esr")
			h.row("Installed", "", "chrome@system, chromium, edge, safari")
		case "cache", "cache list", "cache prune":
			h.cacheHelp(command)
		default:
			h.overview()
		}
	})
}

func (h *helpPage) buildTargets() {
	h.section("Targets", "")
	h.row("Chrome", " (default)", "latest, 155, 155.0.8059.84")
	h.row("Chrome channels", "", "chrome@stable, chrome@beta, chrome@dev")
	h.row("", "", "chrome@canary")
	h.row("Firefox", "", "firefox@latest, firefox@140, firefox@140.0")
	h.row("Firefox channels", "", "firefox@stable, firefox@esr")
}

func (h *helpPage) cacheHelp(command string) {
	switch command {
	case "cache list":
		h.line(h.cmd("zinc cache list"))
		h.line("Show downloaded browsers. Pass any listed target to " + h.cmd("zinc run") + " " + h.flag("-c") + ".")
		h.section("Examples", "")
		h.example("cache list", "")
		h.example("run", "-c 155.0.8059.84")
	case "cache prune":
		h.line(h.cmd("zinc cache prune"))
		h.line("Delete all downloaded browsers, channel selections and cached field data.")
		h.line("Zinc keeps browser profiles and locally installed browsers.")
		h.section("Before pruning", "")
		h.line("  Close browsers launched from the cache and let downloads finish.")
		h.line("  Review downloaded builds with " + h.cmd("zinc cache list") + ".")
	default:
		h.line(h.cmd("zinc cache") + h.dim(" <command>"))
		h.line("Manage downloaded browsers in ~/.zinc/cache.")
		h.section("Commands", "")
		h.row("list", "", "Show downloaded browsers")
		h.row("prune", "", "Delete cached browsers and field data")
		h.section("Examples", "")
		h.example("cache list", "")
		h.example("cache prune", "--help")
	}
}
