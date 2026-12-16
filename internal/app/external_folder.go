package app

import (
	"context"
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
	dir                           string
	rows, visible                 []externalFolderRow
	expanded                      map[string]bool
	cancel                        context.CancelFunc
	loading, failed, inCollection bool
}

type externalFolderRow struct {
	rel    string
	depth  int
	folder bool
}

// Keep the preorder traversal flat so the virtual list only mounts visible rows.
// A directory without a readable Markdown descendant has no row of its own.
func readExternalMarkdownTree(ctx context.Context, root string) ([]externalFolderRow, error) {
	var rows []externalFolderRow
	var visit func(string, int) error
	visit = func(parent string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := os.ReadDir(filepath.Join(root, parent))
		if err != nil {
			return err
		}
		// ReadDir sorts by name. Defer files until all sibling directories are emitted.
		var files []externalFolderRow
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			rel := filepath.Join(parent, name)
			if entry.IsDir() {
				if name == "node_modules" {
					continue
				}
				start := len(rows)
				rows = append(rows, externalFolderRow{rel, depth, true})
				// An unreadable child must not hide the rest of the tree.
				if err := visit(rel, depth+1); err != nil && ctx.Err() != nil {
					return ctx.Err()
				}
				if len(rows) == start+1 {
					rows = rows[:start]
				}
			} else if entry.Type().IsRegular() && vault.IsMarkdown(name) {
				files = append(files, externalFolderRow{rel, depth, false})
			}
		}
		rows = append(rows, files...)
		return nil
	}
	err := visit("", 0)
	return rows, err
}

func (f *externalFolderView) updateVisible() {
	f.visible = nil
	hiddenBelow := -1
	for _, row := range f.rows {
		if hiddenBelow >= 0 && row.depth > hiddenBelow {
			continue
		}
		hiddenBelow = -1
		f.visible = append(f.visible, row)
		if row.folder && !f.expanded[row.rel] {
			hiddenBelow = row.depth
		}
	}
}

func (a *App) showExternalFolder(dir string) {
	ctx, cancel := context.WithCancel(context.Background())
	folder := &externalFolderView{dir: dir, loading: true, cancel: cancel, expanded: make(map[string]bool)}
	if previous := a.externalFolder; previous != nil {
		previous.cancel()
		if previous.dir == dir {
			folder.rows, folder.visible, folder.expanded = previous.rows, previous.visible, previous.expanded
		}
	}
	a.externalFolder = folder
	a.modelChanged()
	apply := func(rows []externalFolderRow, err error) {
		if a.externalFolder != folder {
			return
		}
		folder.rows, folder.loading, folder.failed = rows, false, err != nil
		folder.updateVisible()
		a.modelChanged()
	}
	if win := a.win; win != nil {
		go func() {
			rows, err := readExternalMarkdownTree(ctx, dir)
			if ctx.Err() == nil {
				win.Update(func() { apply(rows, err) })
			}
		}()
	} else {
		apply(readExternalMarkdownTree(ctx, dir))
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
		a.externalFolder.cancel()
		a.externalFolder = nil
		a.modelChanged()
	}
}

func (a *App) visibleExternalFolder(sp *space.Space) *externalFolderView {
	if f := a.externalFolder; f != nil && !f.inCollection {
		return a.externalFolderFor(sp)
	}
	return nil
}

func (a *App) externalFolderFor(sp *space.Space) *externalFolderView {
	f := a.externalFolder
	if f == nil || !a.prefs.ExternalMarkdownSiblings || !sp.IsExternal() {
		return nil
	}
	return f
}

func (a *App) externalFolderSwitchLabel(sp *space.Space) string {
	if f := a.externalFolderFor(sp); f != nil {
		if f.inCollection {
			return "返回临时目录"
		}
		return "返回外部空间"
	}
	return ""
}

func (a *App) toggleExternalFolder(sp *space.Space) {
	if f := a.externalFolderFor(sp); f != nil {
		f.inCollection = !f.inCollection
		a.modelChanged()
	}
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
			if f == nil || len(f.rows) > 0 {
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
			rows := func() []externalFolderRow {
				a.watchModel()
				if f := a.visibleExternalFolder(sp); f != nil {
					return f.visible
				}
				return nil
			}
			theme := func() *ui.Theme { return a.columnTheme(c, sp) }
			ui.List(rows, func(item externalFolderRow) string { return item.rel }, func(item externalFolderRow, _ ui.ListRow) {
				name := filepath.Base(item.rel)
				full := filepath.Join(dir, item.rel)
				expanded := func() bool {
					a.watchModel()
					f := a.externalFolder
					return f != nil && f.expanded[item.rel]
				}
				selected := func() bool {
					a.watchModel()
					return a.doc != nil && a.doc.space == sp && sp.ExternalFiles[a.doc.rel] == full
				}
				row := ui.ButtonBase().Focusable().Label(name).Tooltip(full).Style(style.Direction(style.Horizontal), style.Width(style.Fill),
					style.Height(a.sidebarRowHeight()), style.Padding(0, 10, 0, 10+float32(min(item.depth, 6)*rowIndent)), style.Gap(8), style.Align(style.Center), style.Radius(a.sidebarRowRadius()),
					style.Cursor(style.CursorPointer))
				if item.folder {
					row.Expanded(expanded)
				}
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
					if item.folder {
						folderGlyph(a.columnLook(sp), expanded(), false, expanded)
					} else {
						ui.Icon(iconFile).Style(style.FontSize(a.sidebarRowIconSize()), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
					}
					ui.Text(name).Style(style.FontSize(a.sidebarRowFontSize()), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				})
				row.OnClick(func() {
					if f := a.visibleExternalFolder(sp); f != nil && f.dir == dir && !selected() && !a.modalBlocksSidebarKeys() {
						if item.folder {
							if f.expanded[item.rel] {
								delete(f.expanded, item.rel)
							} else {
								f.expanded[item.rel] = true
							}
							f.updateVisible()
							a.modelChanged()
							return
						}
						resolved, err := filepath.EvalSymlinks(full)
						if info, statErr := os.Lstat(full); err != nil || resolved != full || statErr != nil || !info.Mode().IsRegular() {
							a.notify("文件已被移动或删除：%s", full)
							a.showExternalFolder(dir)
							return
						}
						a.openFileFromFolder(full, f)
					}
				})
			}).RowHeight(a.sidebarRowHeight()).Style(style.Grow(1), style.MinHeight(0))
		})
	})
}
