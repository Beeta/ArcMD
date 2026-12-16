package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/egoist/mygo/ui"
)

func siblingFixture(t *testing.T) (first, sibling string) {
	t.Helper()
	first = externalFile(t, "计划.md", "# 计划\n\n第一篇的正文")
	dir := filepath.Join(filepath.Dir(first), "写作资料")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(first, filepath.Join(dir, filepath.Base(first))); err != nil {
		t.Fatal(err)
	}
	first = filepath.Join(dir, filepath.Base(first))
	sibling = filepath.Join(dir, "资料.MARKDOWN")
	for _, name := range []string{filepath.Base(sibling), "README.md", "第三篇.mdx", ".hidden.md", "数据.db.md", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("# 另一篇\n\n第二篇的正文"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "子目录.md"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "子目录.md", "nested.md"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	// Symlinks may be unavailable to unprivileged Windows test runners.
	_ = os.Symlink(first, filepath.Join(dir, "link.md"))
	return first, sibling
}

func TestExternalFolderSidebar(t *testing.T) {
	a, tt := newTestApp(t)
	first, sibling := siblingFixture(t)
	if !a.openSystemFile(first) || a.externalFolder != nil {
		t.Fatal("default open should use the existing external list")
	}
	a.openSettings(tabGeneral)
	const label = "打开外部 Markdown 时显示同目录文档"
	scrollSettingsTo(t, tt, label)
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if saved, err := a.prefStore.Load(); err != nil || !saved.ExternalMarkdownSiblings {
		t.Fatalf("preference not saved: %v", err)
	}
	a.settingsOpen = false
	a.modelChanged()
	if !a.openSystemFile(first) {
		t.Fatal("could not reopen external Markdown")
	}
	folder := a.externalFolder
	if folder == nil || !slices.Equal(folder.rows, []externalFolderRow{
		{"子目录.md", 0, true}, {filepath.Join("子目录.md", "nested.md"), 1, false}, {"README.md", 0, false}, {"第三篇.mdx", 0, false}, {"计划.md", 0, false}, {"资料.MARKDOWN", 0, false},
	}) {
		t.Fatalf("unexpected folder listing: %+v", folder)
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("同目录 Markdown") || !tt.HasText(filepath.Base(sibling)) {
		t.Fatal("sibling list not visible")
	}
	if tt.HasText("nested.md") || folder.visible[0].rel != "子目录.md" {
		t.Fatal("folders should precede README.md and start collapsed")
	}
	assertSavedExternalCount(t, a, 1)
	count := len(a.state.Spaces)
	if err := tt.Click(filepath.Base(sibling)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.doc.fullPath() != sibling || len(a.state.Spaces) != count {
		t.Fatal("click should open the sibling without creating a space")
	}
	assertSavedExternalCount(t, a, 2)
	nested := filepath.Join(filepath.Dir(first), "子目录.md", "nested.md")
	if err := tt.Click("子目录.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("nested.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.doc.fullPath() != nested || a.externalFolder != folder || !tt.HasText(filepath.Base(sibling)) {
		t.Fatal("nested document should open without replacing its original tree")
	}
	assertSavedExternalCount(t, a, 3)
	if err := tt.Click(filepath.Base(sibling)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("子目录.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("nested.md") {
		t.Fatal("folder did not collapse")
	}
	if err := tt.Click("返回外部空间"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("返回临时目录") || tt.HasText("同目录 Markdown") || a.doc.fullPath() != sibling {
		t.Fatal("switch should retain the document and offer the temporary view")
	}
	if err := tt.Click("返回临时目录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("返回外部空间") || !tt.HasText("同目录 Markdown") || tt.HasText("nested.md") {
		t.Fatal("switch back should restore the tree and its collapsed state")
	}
}

func assertSavedExternalCount(t *testing.T, a *App, want int) {
	t.Helper()
	saved, err := a.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if ext := saved.Get(space.ExternalID); ext == nil || len(ext.ExternalFiles) != want {
		t.Fatalf("saved external collection = %+v, want %d files", ext, want)
	}
}

func TestExternalFolderNavigation(t *testing.T) {
	a, _ := newTestApp(t)
	root := a.state.ActiveSpace().Root
	inSpace := filepath.Join(root, "existing.md")
	if err := os.WriteFile(inSpace, []byte("# Existing space"), 0600); err != nil {
		t.Fatal(err)
	}
	a.prefs.ExternalMarkdownSiblings = true
	first, _ := siblingFixture(t)
	second := externalFile(t, "other.md", "# Other folder")
	if !a.openSystemFile(first) || !a.openSystemFile(second) || a.externalFolder == nil || a.externalFolder.dir != filepath.Dir(second) {
		t.Fatal("opening an unrelated external file should replace the directory listing")
	}
	html := filepath.Join(filepath.Dir(second), "external.html")
	if err := os.WriteFile(html, []byte("<h1>External HTML</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	if !a.openSystemFile(html) || a.externalFolder != nil || !a.doc.space.IsExternal() {
		t.Fatal("opening a non-Markdown external document should restore the collection")
	}
	if !a.openSystemFile(second) || a.externalFolder == nil {
		t.Fatal("expected the temporary listing to reopen")
	}
	if !a.openSystemFile(inSpace) || a.doc.space.IsExternal() || a.externalFolder != nil {
		t.Fatal("existing spaces should take precedence over the external directory listing")
	}
}

func TestExternalFolderSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT for external Markdown directory")
	a, tt := newTestApp(t)
	first, _ := siblingFixture(t)
	a.prefs.ExternalMarkdownSiblings = true
	if !a.openSystemFile(first) {
		t.Fatal("could not open external Markdown")
	}
	settle := func() {
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	settle()
	savePNG(t, filepath.Join(dir, "external-folder.png"), tt)
	if err := tt.Click("返回外部空间"); err != nil {
		t.Fatal(err)
	}
	settle()
	savePNG(t, filepath.Join(dir, "external-folder-return.png"), tt)
	if err := tt.Click("返回临时目录"); err != nil {
		t.Fatal(err)
	}
	settle()
	tt.SetDark(true)
	theme := space.ThemeOf(a.state.ActiveSpace())
	theme.Appearance = space.AppearanceDark
	a.state.ActiveSpace().SetTheme(theme)
	a.modelChanged()
	settle()
	savePNG(t, filepath.Join(dir, "external-folder-dark.png"), tt)
	tt.SetDark(false)
	a.openSettings(tabGeneral)
	settle()
	savePNG(t, filepath.Join(dir, "external-folder-settings.png"), tt)
}

func TestExternalFolderKeyboard(t *testing.T) {
	a, tt := newTestApp(t)
	first, sibling := siblingFixture(t)
	a.prefs.ExternalMarkdownSiblings = true
	if !a.openSystemFile(first) {
		t.Fatal("could not open external Markdown")
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Focus(filepath.Base(sibling)); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.doc.fullPath() != sibling {
		t.Fatal("Enter should open the focused sibling")
	}
}
