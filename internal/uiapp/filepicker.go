package uiapp

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"mago/internal/downloader"
	"mago/internal/format"
)

type pickerFile struct {
	downloader.FileEntry
	Selected bool
}

type filePicker struct {
	open     bool
	infohash string
	name     string
	files    []pickerFile
	isNew    bool
	err      string
}

type fileNode struct {
	name     string
	path     string
	dir      bool
	file     int
	children []*fileNode
}

func (d *filePicker) stats() (selected int, bytes int64) {
	for _, f := range d.files {
		if f.Selected {
			selected++
			bytes += f.Length
		}
	}
	return
}

func (d *filePicker) setAll(selected bool) {
	for i := range d.files {
		d.files[i].Selected = selected
	}
	d.err = ""
}

func (d *filePicker) invert() {
	for i := range d.files {
		d.files[i].Selected = !d.files[i].Selected
	}
	d.err = ""
}

// openFilePickerForNew 打开新建任务的文件选择框，默认全部选中。
func (a *app) openFilePickerForNew(infohash, name string, entries []downloader.FileEntry, isNew bool) {
	files := make([]pickerFile, 0, len(entries))
	for _, e := range entries {
		files = append(files, pickerFile{FileEntry: e, Selected: true})
	}
	a.filePicker = filePicker{
		open:     true,
		infohash: infohash,
		name:     name,
		files:    files,
		isNew:    isNew,
	}
}

func (a *app) openFilePicker(infohash string) {
	if a.session == nil {
		a.say(tr("picker.session_missing"))
		return
	}
	entries, selected, err := a.session.Files(infohash)
	if err != nil {
		a.say(tr("picker.read_fail", err.Error()))
		return
	}
	chosen := make(map[int]bool, len(selected))
	for _, i := range selected {
		chosen[i] = true
	}
	files := make([]pickerFile, 0, len(entries))
	for _, e := range entries {
		files = append(files, pickerFile{FileEntry: e, Selected: chosen[e.Index]})
	}
	a.filePicker = filePicker{
		open:     true,
		infohash: infohash,
		name:     a.sessionTaskName(infohash),
		files:    files,
		isNew:    false,
	}
}

func (a *app) sessionTaskName(infohash string) string {
	for i := range a.tasks {
		if strings.EqualFold(a.tasks[i].InfoHash, infohash) {
			return a.tasks[i].Name
		}
	}
	return infohash
}

func (a *app) confirmFilePicker() {
	d := &a.filePicker
	if a.session == nil {
		d.err = tr("picker.session_missing")
		return
	}
	indexes := make([]int, 0, len(d.files))
	for _, f := range d.files {
		if f.Selected {
			indexes = append(indexes, f.Index)
		}
	}
	if len(indexes) == 0 {
		d.err = tr("picker.need_one")
		return
	}
	if err := a.session.StartSelected(d.infohash, indexes); err != nil {
		d.err = err.Error()
		return
	}
	d.open = false
	a.reloadTasks()
	count, _ := d.stats()
	a.say(tr("picker.started", count))
}

func (a *app) cancelFilePicker() {
	d := &a.filePicker
	d.open = false
	delete(a.pendingNew, d.infohash)
	if d.isNew {
		if a.session != nil {
			a.session.Remove(d.infohash)
		}
		if a.st != nil {
			_ = a.st.Delete(d.infohash)
		}
		a.reloadTasks()
		a.say(tr("picker.cancel_new"))
	}
}

func (a *app) filePickerView(c *ui.Context) {
	p := a.pal
	d := &a.filePicker
	ui.DialogBase(c.Key("select-files-dialog"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.42))
		panel.Width(680).Padding(24).Radius(18).Gap(12).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})

		ui.Text(c, tr("picker.title")).FontSize(17).FontWeight(700)
		name := d.name
		if name == "" {
			name = d.infohash
		}
		ui.Text(c, elideFileName(name, 88)).FontSize(12.5).TextColor(p.muted).SingleLine().Tooltip(name)

		selected, bytes := d.stats()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tr("picker.stats", selected, len(d.files), format.HumanBytes(bytes))).
				FontSize(12).FontWeight(600).TextColor(p.accent).Grow(1)
			if pillButton(c.Key("pick-all"), nil, tr("picker.all"), p.hover.Over(p.bg), p.text).Clicked() {
				d.setAll(true)
			}
			if pillButton(c.Key("pick-none"), nil, tr("picker.none"), p.hover.Over(p.bg), p.text).Clicked() {
				d.setAll(false)
			}
			if pillButton(c.Key("pick-invert"), nil, tr("picker.invert"), p.hover.Over(p.bg), p.text).Clicked() {
				d.invert()
			}
		})

		ui.Scroll(c.Key("pick-scroll")).FillWidth().Height(340).Padding(12, 14).
			Background(p.list).Radius(10).Children(func() {
			nodes := buildFileTree(d.files)
			if len(nodes) == 0 {
				ui.Text(c, tr("picker.empty")).FontSize(12).TextColor(p.faint)
				return
			}
			// 表头：名称 / 类型 / 大小。类型列独立展示后缀，
			// 即使文件名被中间省略，扩展名也始终在固定位置可见。
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(0, 0, 8, 0).Children(func() {
				ui.Text(c, tr("picker.col_name")).FontSize(10.5).FontWeight(600).
					TextColor(p.faint).Grow(1).MinWidth(0)
				ui.Text(c, tr("picker.col_type")).FontSize(10.5).FontWeight(600).
					TextColor(p.faint).Width(pickerTypeColWidth).TextAlign(ui.End).Shrink(0)
				ui.Text(c, tr("picker.col_size")).FontSize(10.5).FontWeight(600).
					TextColor(p.faint).Width(pickerSizeColWidth).TextAlign(ui.End).Shrink(0)
			})
			for _, node := range nodes {
				a.fileNodeView(c, node, 0)
			}
		})

		if d.err != "" {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconAlert).Size(13, 13).TextColor(ui.Hex("#ef4444"))
				ui.Text(c, d.err).FontSize(12).TextColor(ui.Hex("#ef4444"))
			})
		}

		ui.Row(c).Gap(10).Justify(ui.End).Margin(4, 0, 0, 0).Children(func() {
			if pillButton(c.Key("pick-cancel"), nil, tr("common.cancel"), p.hover.Over(p.bg), p.text).Clicked() {
				a.cancelFilePicker()
			}
			if pillButton(c.Key("pick-ok"), iconDownload, tr("picker.start"), p.accent, p.onAccent).Clicked() {
				a.confirmFilePicker()
			}
		})
	})
}

func (a *app) fileNodeView(c *ui.Context, node *fileNode, depth int) {
	// 层级缩进由 CheckboxGroup 内建，这里不再叠加 Padding，
	// 否则嵌套目录会出现双重缩进，右侧类型/大小列也会越挤越窄。
	// depth 只用于随层级递减名称可用宽度。
	nameWidth := 56 - depth*4
	if nameWidth < 16 {
		nameWidth = 16
	}
	if node.dir {
		ui.CheckboxGroup(c.Key("pick-dir-"+node.path), elideMiddle(node.name, nameWidth+8), func() {
			for _, child := range node.children {
				a.fileNodeView(c, child, depth+1)
			}
		}).Tooltip(node.path)
		return
	}
	if node.file < 0 || node.file >= len(a.filePicker.files) {
		return
	}
	f := &a.filePicker.files[node.file]
	// 叶子行只显示文件名（目录层级已由树表达），并做「保留扩展名的中间省略」；
	// 类型列单独展示后缀，大小列右对齐；悬停显示完整相对路径。
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Checkbox(c.Key(fmt.Sprintf("pick-file-%d", f.Index)), &f.Selected, elideFileName(node.name, nameWidth)).
			FontSize(12.5).Grow(1).MinWidth(0).Tooltip(f.Path)
		ui.Text(c, extLabel(node.name)).FontSize(10.5).TextColor(a.pal.muted).
			Width(pickerTypeColWidth).TextAlign(ui.End).Shrink(0)
		ui.Text(c, format.HumanBytes(f.Length)).FontSize(11).TextColor(a.pal.faint).
			Width(pickerSizeColWidth).TextAlign(ui.End).Shrink(0)
	})
}

func buildFileTree(files []pickerFile) []*fileNode {
	root := &fileNode{dir: true}
	for i, f := range files {
		parts := strings.Split(strings.ReplaceAll(f.Path, "\\", "/"), "/")
		node := root
		for _, part := range parts[:len(parts)-1] {
			if part == "" {
				continue
			}
			child := findChildDir(node, part)
			if child == nil {
				path := part
				if node.path != "" {
					path = node.path + "/" + part
				}
				child = &fileNode{name: part, path: path, dir: true}
				node.children = append(node.children, child)
			}
			node = child
		}
		leaf := parts[len(parts)-1]
		if leaf == "" {
			leaf = f.Path
		}
		node.children = append(node.children, &fileNode{name: leaf, path: f.Path, file: i})
	}
	return root.children
}

func findChildDir(node *fileNode, name string) *fileNode {
	for _, child := range node.children {
		if child.dir && child.name == name {
			return child
		}
	}
	return nil
}
