// Command initproject rewrites the template's identity — Go module path, app
// name, database name — into a new project.
//
// It is meant to be the single mechanical step an agent or a human runs after
// cloning the template. It refuses to run twice: the TEMPLATE_NOT_INITIALIZED
// marker only exists in an uninitialized fork, and is deleted on success. A
// failure restores the original files, so the same command can run again.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

const (
	templateModule = "github.com/Hidayathamir/golang-clean-architecture"
	templateName   = "golang-clean-architecture"
	// templateShort is the prefix used by docker Compose project names, which
	// are shorter than the full project name.
	templateShort = "golang-clean-arch"
	templateDB    = "golang_clean_architecture"
	templateTitle = "Golang Clean Architecture Template"
	// templateTitleBare is the swagger @title, without the "Template" suffix.
	templateTitleBare = "Golang Clean Architecture"

	markerFile     = "TEMPLATE_NOT_INITIALIZED"
	bootstrapStart = "<!-- BOOTSTRAP:START -->"
	bootstrapEnd   = "<!-- BOOTSTRAP:END -->"
)

// skipDirs holds directories that are generated, vendored, or local state:
// rewriting them is either pointless or gets overwritten on the next run.
var skipDirs = map[string]bool{
	".git":         true,
	".codegraph":   true,
	".gocache":     true,
	"node_modules": true,
	"venv":         true,
	"logs":         true,
	"strix_runs":   true,
	"data":         true,
}

// textExt lists the extensions that can carry the template identity. Binary
// assets and images are never touched.
var textExt = map[string]bool{
	".go":   true,
	".json": true,
	".md":   true,
	".yml":  true,
	".yaml": true,
	".toml": true,
	".sh":   true,
	".mod":  true,
	".sql":  true,
}

func main() {
	name := flag.String("name", "", "new project name, e.g. youtube-clone")
	module := flag.String("module", "", "new Go module path, e.g. github.com/me/youtube-clone")
	db := flag.String("db", "", "new database name (default: name with - and . replaced by _)")
	flag.Parse()

	if err := run(*name, *module, *db); err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
}

func run(name, module, db string) error {
	if name == "" || module == "" {
		return fmt.Errorf("usage: make init-project NAME=<project> MODULE=<go module path> [DB=<db name>]")
	}
	if strings.ContainsAny(name, " /\\") {
		return fmt.Errorf("project name %q must not contain spaces or slashes", name)
	}

	if _, err := os.Stat(markerFile); err != nil {
		return fmt.Errorf("already initialized (%s is gone); refusing to rewrite again", markerFile)
	}
	if err := checkGoMod(); err != nil {
		return err
	}
	if err := checkGenerators(); err != nil {
		return err
	}

	if db == "" {
		db = strings.NewReplacer("-", "_", ".", "_").Replace(name)
	}

	saved, err := takeBackup()
	if err != nil {
		return err
	}

	// The reason signals are caught is because an interrupted generator must still lead to a restored tree.
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupted)

	renamed, err := rename(module, name, db)
	if err == nil && len(interrupted) > 0 {
		err = errors.New("interrupted")
	}
	if err != nil {
		if restoreErr := saved.restore(); restoreErr != nil {
			return fmt.Errorf("%w\nrestoring the template also failed; run `git checkout . && git clean -n` to inspect it: %w", err, restoreErr)
		}
		return fmt.Errorf("%w\nthe template was restored; fix the problem and run init-project again", err)
	}

	fmt.Printf("✅ Renamed %d files\n", renamed)
	fmt.Printf("   module:   %s\n", module)
	fmt.Printf("   project:  %s\n", name)
	fmt.Printf("   database: %s\n", db)
	fmt.Println()

	if err := activateHooks(); err != nil {
		return err
	}
	fmt.Println("Next: make setup")
	return nil
}

// rename rewrites the tree and removes the marker last, so the marker is gone
// only when the whole project is renamed and its generated code is rebuilt.
func rename(module, name, db string) (int, error) {
	renamed, err := rewriteTree(module, name, db)
	if err != nil {
		return 0, err
	}
	// The reason the bootstrap section goes away is because its instructions apply only before the rename.
	if err := stripBootstrap("README.md"); err != nil {
		return 0, err
	}
	if err := regenerate(); err != nil {
		return 0, err
	}
	if err := os.Remove(markerFile); err != nil {
		return 0, fmt.Errorf("remove %s: %w", markerFile, err)
	}
	return renamed, nil
}

// activateHooks turns the shared hooks on (core.hooksPath = .githooks) so a
// new project enforces the template rules from its first commit, with no
// separate setup step. `make setup` still does the same thing idempotently.
func activateHooks() error {
	cmd := exec.Command("git", "config", "core.hooksPath", ".githooks")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("activate git hooks: %w\n%s\nrun `make setup` to activate them manually", err, out)
	}
	cmd = exec.Command("git", "config", "core.hooksPath")
	out, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(out)) != ".githooks" {
		return fmt.Errorf("activate git hooks: core.hooksPath is not .githooks; run `make setup` to activate them manually")
	}
	fmt.Println("✅ Git hooks activated (core.hooksPath = .githooks)")
	return nil
}

// checkGenerators fails before anything is touched: generated code is only
// correct after it is regenerated, so a half-renamed tree is worse than none.
func checkGenerators() error {
	for _, tool := range []string{"swag", "moq"} {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("%s not found: install it and re-run (see `make check-tools`)", tool)
		}
	}
	return nil
}

// regenerate rebuilds the generated trees instead of rewriting them: their
// contents derive from the module path, so a text substitution cannot produce
// what the generators would.
func regenerate() error {
	for _, target := range []string{"generate", "swag"} {
		cmd := exec.Command("make", target)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("make %s: %w\n%s", target, err, out)
		}
		fmt.Printf("✅ make %s\n", target)
	}
	return nil
}

func checkGoMod() error {
	b, err := os.ReadFile("go.mod")
	if err != nil {
		return fmt.Errorf("read go.mod (run this from the repository root): %w", err)
	}
	if !strings.Contains(string(b), "module "+templateModule) {
		return fmt.Errorf("go.mod already points at another module; refusing to rewrite again")
	}
	return nil
}

// rewriteTree applies the replacements in order — full module path first, so the
// shorter name patterns do not partially rewrite it.
func rewriteTree(module, name, db string) (int, error) {
	renamed := 0

	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && (skipDirs[d.Name()] || isGenerated(path)) {
				return filepath.SkipDir
			}
			return nil
		}
		if !isTextFile(path) {
			return nil
		}

		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		original := string(b)

		next := original
		for _, r := range replacements(module, name, db) {
			next = strings.ReplaceAll(next, r.old, r.new)
		}
		for _, r := range regexReplacements(name) {
			next = r.re.ReplaceAllString(next, r.new)
		}
		if next == original {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(next), info.Mode().Perm()); err != nil {
			return err
		}
		renamed++
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("rewrite tree: %w", err)
	}
	return renamed, nil
}

type replacement struct{ old, new string }

func replacements(module, name, db string) []replacement {
	return []replacement{
		{templateModule, module},
		{templateDB, db},
		{templateName, name},
		{templateShort, name},
		{templateTitle, titleCase(name)},
		// The swagger @title is the bare name, without the "Template" suffix.
		{templateTitleBare, titleCase(name)},
	}
}

type regexReplacement struct {
	re  *regexp.Regexp
	new string
}

// regexReplacements handles identity fragments that only appear as a suffix,
// such as legacy session/container suffixes (`-clean-arch`). The word
// boundary keeps prose like "clean architecture" intact.
func regexReplacements(name string) []regexReplacement {
	return []regexReplacement{
		{regexp.MustCompile(`-clean-arch\b`), "-" + name},
	}
}

// titleCase turns "youtube-clone" into "Youtube Clone" for human-facing titles.
func titleCase(name string) string {
	fields := strings.FieldsFunc(name, func(r rune) bool {
		return r == '-' || r == '_' || r == '.' || r == ' '
	})
	for i, f := range fields {
		fields[i] = strings.ToUpper(f[:1]) + f[1:]
	}
	return strings.Join(fields, " ")
}

func isTextFile(path string) bool {
	base := filepath.Base(path)
	if base == "Makefile" || base == "Dockerfile" {
		return true
	}
	return textExt[filepath.Ext(path)]
}

// isGenerated reports whether a directory is produced by a generator. Its files
// are rebuilt from the renamed sources, so rewriting them would only produce
// output the generator would never write.
func isGenerated(path string) bool {
	return path == "api" || path == "internal/mock"
}

// stripBootstrap removes the marked section from a file, if present. The section
// is the template-only "new project from this template" instructions.
func stripBootstrap(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read %s: %w", path, err)
	}

	s := string(b)
	start := strings.Index(s, bootstrapStart)
	end := strings.Index(s, bootstrapEnd)
	if start < 0 || end < 0 || end < start {
		return nil
	}
	end += len(bootstrapEnd)

	next := strings.TrimRight(s[:start], "\n") + "\n\n" + strings.TrimLeft(s[end:], "\n")

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	if err := os.WriteFile(path, []byte(next), info.Mode().Perm()); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
