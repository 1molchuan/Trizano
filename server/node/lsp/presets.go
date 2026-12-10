// Ported from github.com/Licoy/huncrow internal/lsp/presets.go (v0.6.0,
// commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

package lsp

import "encoding/json"

// preset is a server of huncrow's preset catalog, with an install hint per
// operating system.
type preset struct {
	ServerSpec
	macOS, linux, windows string
	macOSCommand          []string
}

// presets are huncrow's 26 preset servers for goos, by the language they
// serve. Unlike huncrow, which offers them to be added to the settings, the
// node uses each one it finds installed. On Windows npm's .cmd launchers run
// directly: sysproc refuses arguments cmd.exe would change.
func presets(goos string) []ServerSpec {
	const (
		vscodeBrew = "brew install vscode-langservers-extracted"
		vscodeNPM  = "npm install -g vscode-langservers-extracted"
		csharpTool = "dotnet tool install --global csharp-ls"
		tsgoNPM    = "npm install -g @typescript/native-preview"
	)
	catalog := []preset{
		{
			ServerSpec: ServerSpec{
				Name: "astro-language-server", Command: "astro-ls", Args: []string{"--stdio"}, Languages: []string{"astro"},
				FileTypes: map[string]string{".astro": "astro"},
				RootMarkers: []string{
					"astro.config.mjs", "astro.config.ts", "astro.config.js", "astro.config.cjs",
					"package.json", "tsconfig.json", "jsconfig.json",
				},
				// The server refuses to initialize without a TypeScript
				// library, and only type-checks when validation is enabled.
				InitOptions: json.RawMessage(`{"typescript":{"tsdk":"${workspaceFolder}/node_modules/typescript/lib"}}`),
				Settings:    json.RawMessage(`{"typescript":{"validate":{"enable":true}}}`),
			},
			macOS: "npm install -g @astrojs/language-server", linux: "npm install -g @astrojs/language-server", windows: "npm install -g @astrojs/language-server",
		},
		{
			ServerSpec: ServerSpec{
				Name: "bash-language-server", Command: "bash-language-server", Args: []string{"start"}, Languages: []string{"shellscript"},
				FileTypes: map[string]string{".sh": "shellscript", ".bash": "shellscript", ".bashrc": "shellscript", ".bash_profile": "shellscript"},
			},
			macOS: "brew install bash-language-server", linux: "npm install -g bash-language-server", windows: "npm install -g bash-language-server",
		},
		{
			ServerSpec: ServerSpec{
				Name: "csharp-ls", Command: "csharp-ls", Languages: []string{"csharp"},
				FileTypes:   map[string]string{".cs": "csharp"},
				RootMarkers: []string{"Directory.Build.props", "global.json"},
			},
			macOS: csharpTool, linux: csharpTool, windows: csharpTool,
		},
		{
			ServerSpec: ServerSpec{
				Name: "vscode-css-language-server", Command: "vscode-css-language-server", Args: []string{"--stdio"}, Languages: []string{"css"},
				FileTypes: map[string]string{".css": "css"},
			},
			macOS: vscodeBrew, linux: vscodeNPM, windows: vscodeNPM,
		},
		{
			ServerSpec: ServerSpec{
				Name: "dart", Command: "dart", Args: []string{"language-server", "--protocol=lsp"}, Languages: []string{"dart"},
				FileTypes:   map[string]string{".dart": "dart"},
				RootMarkers: []string{"pubspec.yaml"},
			},
			macOS: "brew tap dart-lang/dart && brew trust dart-lang/dart && brew install dart",
			linux: "sudo apt-get install dart", windows: "winget install --id=Google.DartSDK -e",
		},
		{
			ServerSpec: ServerSpec{
				Name: "docker-langserver", Command: "docker-langserver", Args: []string{"--stdio"}, Languages: []string{"dockerfile"},
				FileTypes: map[string]string{"Dockerfile": "dockerfile", "Containerfile": "dockerfile", ".dockerfile": "dockerfile", ".containerfile": "dockerfile"},
			},
			macOS: "brew install dockerfile-language-server", linux: "npm install -g dockerfile-language-server-nodejs", windows: "npm install -g dockerfile-language-server-nodejs",
		},
		{
			ServerSpec: ServerSpec{
				Name: "elixir-ls", Command: "elixir-ls", Languages: []string{"elixir"},
				FileTypes:   map[string]string{".ex": "elixir", ".exs": "elixir"},
				RootMarkers: []string{"mix.exs"},
			},
			macOS: "brew install elixir-ls", linux: "brew install elixir-ls",
		},
		{
			ServerSpec: ServerSpec{
				Name: "vscode-html-language-server", Command: "vscode-html-language-server", Args: []string{"--stdio"}, Languages: []string{"html"},
				FileTypes: map[string]string{".html": "html", ".htm": "html"},
			},
			macOS: vscodeBrew, linux: vscodeNPM, windows: vscodeNPM,
		},
		{
			ServerSpec: ServerSpec{
				Name: "haskell-language-server", Command: "haskell-language-server-wrapper", Args: []string{"--lsp"}, Languages: []string{"haskell"},
				FileTypes:   map[string]string{".hs": "haskell"},
				RootMarkers: []string{"hie.yaml", "cabal.project", "stack.yaml"},
			},
			macOS: "brew install haskell-language-server", linux: "ghcup install hls", windows: "ghcup install hls",
		},
		{
			ServerSpec: ServerSpec{
				Name: "vscode-json-language-server", Command: "vscode-json-language-server", Args: []string{"--stdio"}, Languages: []string{"json"},
				FileTypes: map[string]string{".json": "json"},
			},
			macOS: vscodeBrew, linux: vscodeNPM, windows: vscodeNPM,
		},
		{
			ServerSpec: ServerSpec{
				Name: "jdtls", Command: "jdtls", Languages: []string{"java"},
				FileTypes:   map[string]string{".java": "java"},
				RootMarkers: []string{"pom.xml", "settings.gradle", "settings.gradle.kts", "build.gradle", "build.gradle.kts"},
			},
			macOS: "brew install jdtls", linux: "brew install jdtls", windows: "scoop install python jdtls",
		},
		{
			ServerSpec: ServerSpec{
				Name: "kotlin-lsp", Command: "kotlin-lsp", Args: []string{"--stdio"}, Languages: []string{"kotlin"},
				FileTypes:   map[string]string{".kt": "kotlin", ".kts": "kotlin"},
				RootMarkers: []string{"settings.gradle", "settings.gradle.kts", "pom.xml", "build.gradle", "build.gradle.kts", "workspace.json"},
			},
			macOS: "brew install JetBrains/utils/kotlin-lsp", windows: "scoop install kotlin-lsp",
		},
		{
			ServerSpec: ServerSpec{
				Name: "lua-language-server", Command: "lua-language-server", Languages: []string{"lua"},
				FileTypes:   map[string]string{".lua": "lua"},
				RootMarkers: []string{".luarc.json", ".luarc.jsonc"},
				Settings:    hintsOfLua,
			},
			macOS: "brew install lua-language-server", linux: "brew install lua-language-server", windows: "scoop install lua-language-server",
		},
		{
			ServerSpec: ServerSpec{
				Name: "marksman", Command: "marksman", Args: []string{"server"}, Languages: []string{"markdown"},
				FileTypes:   map[string]string{".md": "markdown", ".markdown": "markdown"},
				RootMarkers: []string{".marksman.toml"},
			},
			macOS: "brew install marksman", linux: "sudo snap install marksman", windows: "scoop install marksman",
		},
		{
			ServerSpec: ServerSpec{
				Name: "ocamllsp", Command: "ocamllsp", Languages: []string{"ocaml"},
				FileTypes:   map[string]string{".ml": "ocaml", ".mli": "ocaml"},
				RootMarkers: []string{"dune-project", "dune-workspace"},
			},
			macOS: "opam install ocaml-lsp-server", linux: "opam install ocaml-lsp-server", windows: "opam install ocaml-lsp-server",
		},
		{
			ServerSpec: ServerSpec{
				Name: "intelephense", Command: "intelephense", Args: []string{"--stdio"}, Languages: []string{"php"},
				FileTypes:   map[string]string{".php": "php", ".phtml": "php"},
				RootMarkers: []string{"composer.json"},
			},
			macOS: "npm install -g intelephense", linux: "npm install -g intelephense", windows: "npm install -g intelephense",
		},
		{
			ServerSpec: ServerSpec{
				Name: "ruby-lsp", Command: "ruby-lsp", Languages: []string{"ruby"},
				FileTypes:   map[string]string{".rb": "ruby", ".gemspec": "ruby", "Gemfile": "ruby", "Rakefile": "ruby"},
				RootMarkers: []string{"Gemfile"},
			},
			macOS: "brew install ruby-lsp", linux: "gem install ruby-lsp", windows: "gem install ruby-lsp",
		},
		{
			ServerSpec: ServerSpec{
				Name: "metals", Command: "metals", Languages: []string{"scala"},
				FileTypes:   map[string]string{".scala": "scala", ".sc": "scala"},
				RootMarkers: []string{"build.sbt", "build.sc", "build.mill", "project.scala", "pom.xml"},
			},
			macOS: "brew install metals", linux: "cs install metals", windows: "cs install metals",
		},
		{
			ServerSpec: ServerSpec{
				Name: "svelte-language-server", Command: "svelteserver", Args: []string{"--stdio"}, Languages: []string{"svelte"},
				FileTypes:   map[string]string{".svelte": "svelte"},
				RootMarkers: []string{"svelte.config.js", "package.json"},
			},
			macOS: "npm install -g svelte-language-server", linux: "npm install -g svelte-language-server", windows: "npm install -g svelte-language-server",
		},
		{
			ServerSpec: ServerSpec{
				Name: "sourcekit-lsp", Command: "sourcekit-lsp", Languages: []string{"swift"},
				FileTypes:   map[string]string{".swift": "swift"},
				RootMarkers: []string{"Package.swift", "compile_commands.json"},
			},
			macOS: "xcode-select --install", linux: "swiftly install latest", windows: "winget install --id Swift.Toolchain -e --source winget",
			macOSCommand: []string{"xcrun", "sourcekit-lsp"},
		},
		{
			ServerSpec: ServerSpec{
				Name: "taplo", Command: "taplo", Args: []string{"lsp", "stdio"}, Languages: []string{"toml"},
				FileTypes:   map[string]string{".toml": "toml"},
				RootMarkers: []string{".taplo.toml", "taplo.toml"},
			},
			macOS: "brew install taplo", linux: "cargo install taplo-cli --locked --features lsp", windows: "scoop install taplo",
		},
		{
			ServerSpec: ServerSpec{
				Name: "terraform-ls", Command: "terraform-ls", Args: []string{"serve"}, Languages: []string{"terraform"},
				// .tfvars requires a different language id.
				FileTypes:   map[string]string{".tf": "terraform"},
				RootMarkers: []string{".terraform", ".terraform.lock.hcl"},
			},
			macOS: "brew install hashicorp/tap/terraform-ls", linux: "sudo apt install terraform-ls", windows: "scoop install terraform-ls",
		},
		{
			ServerSpec: ServerSpec{
				Name: "tsgo", Command: "tsgo", Args: []string{"--lsp", "--stdio"},
				Languages: []string{"typescript", "typescriptreact", "javascript", "javascriptreact"},
				FileTypes: map[string]string{
					".ts": "typescript", ".mts": "typescript", ".cts": "typescript",
					".tsx": "typescriptreact",
					".js":  "javascript", ".mjs": "javascript", ".cjs": "javascript",
					".jsx": "javascriptreact",
				},
				RootMarkers: []string{"tsconfig.json", "jsconfig.json", "package.json"},
			},
			macOS: tsgoNPM, linux: tsgoNPM, windows: tsgoNPM,
		},
		{
			ServerSpec: ServerSpec{
				Name: "vue-language-server", Command: "vue-language-server", Args: []string{"--stdio"}, Languages: []string{"vue"},
				FileTypes:   map[string]string{".vue": "vue"},
				RootMarkers: []string{"package.json", "tsconfig.json"},
			},
			macOS: "brew install vue-language-server", linux: "npm install -g @vue/language-server", windows: "npm install -g @vue/language-server",
		},
		{
			ServerSpec: ServerSpec{
				Name: "yaml-language-server", Command: "yaml-language-server", Args: []string{"--stdio"}, Languages: []string{"yaml"},
				FileTypes:   map[string]string{".yaml": "yaml", ".yml": "yaml"},
				RootMarkers: []string{".yamllint"},
			},
			macOS: "brew install yaml-language-server", linux: "npm install -g yaml-language-server", windows: "npm install -g yaml-language-server",
		},
		{
			ServerSpec: ServerSpec{
				Name: "zls", Command: "zls", Languages: []string{"zig"},
				FileTypes:   map[string]string{".zig": "zig", ".zon": "zig"},
				RootMarkers: []string{"build.zig", "build.zig.zon"},
			},
			macOS: "brew install zls", linux: "brew install zls", windows: "scoop install zls",
		},
	}
	specs := make([]ServerSpec, len(catalog))
	for i, p := range catalog {
		specs[i] = p.ServerSpec
		switch goos {
		case "darwin":
			specs[i].InstallHint = p.macOS
			if p.macOSCommand != nil {
				specs[i].Command, specs[i].Args = p.macOSCommand[0], p.macOSCommand[1:]
			}
		case "windows":
			specs[i].InstallHint = p.windows
		default:
			specs[i].InstallHint = p.linux
		}
	}
	return specs
}
