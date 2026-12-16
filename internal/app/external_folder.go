package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// externalFolderView lists names only. It never adds files to the external
// collection, the search index, or the file watcher.
type externalFolderView struct {
	dir     string
	names   []string
	loading bool
	failed  bool
}

func readExternalMarkdownNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.Type().IsRegular() && !strings.HasPrefix(name, ".") && vault.IsMarkdown(name) {
			names = append(names, name)
		}
	}
	return names, nil
}

func (a *App) showExternalFolder(dir string) {
	folder := &externalFolderView{dir: dir, loading: true}
	if previous := a.externalFolder; previous != nil && previous.dir == dir {
		folder.names = previous.names
	}
	a.externalFolder = folder
	a.modelChanged()
	apply := func(names []string, err error) {
		if a.externalFolder != folder {
			return
		}
		folder.names, folder.loading, folder.failed = names, false, err != nil
		a.modelChanged()
	}
	if win := a.win; win != nil {
		go func() {
			names, err := readExternalMarkdownNames(dir)
			win.Update(func() { apply(names, err) })
		}()
	} else {
		// The headless tester has no window to dispatch back to.
		apply(readExternalMarkdownNames(dir))
	}
}

func (a *App) applyExternalFolderPreference() {
	a.savePrefs()
	if !a.prefs.ExternalMarkdownSiblings {
		a.closeExternalFolder()
		return
	}
	if d := a.doc; d != nil && d.space.IsExternal() {
		if full := d.space.ExternalFiles[d.rel]; vault.IsMarkdown(full) {
			a.showExternalFolder(filepath.Dir(full))
		}
	}
}

func (a *App) closeExternalFolder() {
	if a.externalFolder != nil {
		a.externalFolder = nil
		a.modelChanged()
	}
}

func (a *App) visibleExternalFolder(sp *space.Space) *externalFolderView {
	f := a.externalFolder
	if f == nil || !a.prefs.ExternalMarkdownSiblings || !sp.IsExternal() || a.doc == nil || a.doc.space != sp {
		return nil
	}
	if full := sp.ExternalFiles[a.doc.rel]; !vault.IsMarkdown(full) || filepath.Dir(full) != f.dir {
		return nil
	}
	return f
}

func (a *App) externalFolderSidebar(sp *space.Space, dir string) {
	c := ui.Current()
	ui.Column().Key("external-folder:"+dir).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Column().Style(style.Padding(8, 10), style.Gap(3), style.NoShrink(true)).Children(func() {
			ui.Text(i18n.T("同目录 Markdown")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.TextMuted))
			ui.Text(filepath.Base(dir)).Tooltip(dir).Style(style.FontSize(12), style.SingleLine(true), style.TextColor(style.Palette.TextMuted))
		})
		status := func() string {
			a.watchModel()
			f := a.visibleExternalFolder(sp)
			if f == nil || len(f.names) > 0 {
				return ""
			}
			switch {
			case f.loading:
				return i18n.T("正在读取同目录文档…")
			case f.failed:
				return i18n.T("无法读取同目录文档")
			default:
				return i18n.T("未找到可显示的同目录文档")
			}
		}
		ui.Show(func() bool { return status() != "" }, func() {
			ui.Text(status).Role(ui.RoleStatus).Style(style.Padding(4, 10), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
		density := func() string { a.watchModel(); return a.sidebarDensity() }
		ui.DynamicOn(density, func(string) {
			names := func() []string {
				a.watchModel()
				if f := a.visibleExternalFolder(sp); f != nil {
					return f.names
				}
				return nil
			}
			theme := func() *ui.Theme { return a.columnTheme(c, sp) }
			ui.List(names, func(name string) string { return name }, func(name string, _ ui.ListRow) {
				full := filepath.Join(dir, name)
				selected := func() bool {
					a.watchModel()
					return a.doc != nil && a.doc.space == sp && sp.ExternalFiles[a.doc.rel] == full
				}
				row := ui.ButtonBase().Focusable().Label(name).Tooltip(full).Style(style.Direction(style.Horizontal), style.Width(style.Fill),
					style.Height(a.sidebarRowHeight()), style.Padding(0, 10), style.Gap(8), style.Align(style.Center), style.Radius(a.sidebarRowRadius()),
					style.Cursor(style.CursorPointer))
				over := hoverState(row)
				row.Style(style.Background(func() style.Color {
					if selected() {
						return glass(theme())
					}
					if over.Get() {
						return hoverFill(theme())
					}
					return style.Transparent
				}))
				row.Children(func() {
					ui.Icon(iconFile).Style(style.FontSize(a.sidebarRowIconSize()), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
					ui.Text(name).Style(style.FontSize(a.sidebarRowFontSize()), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				})
				row.OnClick(func() {
					if f := a.visibleExternalFolder(sp); f != nil && f.dir == dir && !selected() && !a.modalBlocksSidebarKeys() {
						if info, err := os.Lstat(full); err != nil || !info.Mode().IsRegular() {
							a.notify("文件已被移动或删除：%s", full)
							a.showExternalFolder(dir)
							return
						}
						a.openSystemFile(full)
					}
				})
			}).RowHeight(a.sidebarRowHeight()).Style(style.Grow(1), style.MinHeight(0))
		})
		ui.Row().Style(style.Padding(6, 0), style.NoShrink(true)).Children(func() {
			a.button("external-folder-back", i18n.T("返回外部空间"), sbtnGhost, false).OnClick(a.closeExternalFolder)
		})
	})
}
