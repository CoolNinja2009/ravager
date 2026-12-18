package scan

import (
	"path/filepath"
	"strings"
	"time"
)

// SampleMax is the largest number of file names that a record keeps.
const SampleMax = 32

// Groups of file extensions. The record counts the files of each group.
const (
	GroupOther = iota
	GroupImage
	GroupVideo
	GroupAudio
	GroupDoc
	GroupArchive
	GroupCode
	GroupExe
	GroupVMDisk
	NumGroups
)

// GroupNames gives the name of each extension group.
var GroupNames = [NumGroups]string{"other", "image", "video", "audio", "doc", "archive", "code", "exe", "vmdisk"}

var extGroup = map[string]int{}

func init() {
	add := func(g int, exts ...string) {
		for _, e := range exts {
			extGroup[e] = g
		}
	}
	add(GroupImage, ".jpg", ".jpeg", ".png", ".gif", ".bmp", ".webp", ".tif", ".tiff", ".heic", ".svg", ".ico", ".raw", ".psd")
	add(GroupVideo, ".mp4", ".mkv", ".avi", ".mov", ".wmv", ".webm", ".flv", ".m4v")
	add(GroupAudio, ".mp3", ".flac", ".wav", ".ogg", ".m4a", ".aac", ".opus", ".wma")
	add(GroupDoc, ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".pdf", ".txt", ".md", ".odt", ".rtf", ".csv")
	add(GroupArchive, ".zip", ".7z", ".rar", ".tar", ".gz", ".bz2", ".xz", ".zst", ".cab")
	add(GroupCode, ".c", ".h", ".cpp", ".hpp", ".go", ".rs", ".py", ".js", ".ts", ".java", ".cs", ".json", ".yaml", ".yml", ".toml", ".html", ".css")
	add(GroupExe, ".exe", ".dll", ".sys", ".msi", ".so", ".lib", ".obj", ".o")
	add(GroupVMDisk, ".vhd", ".vhdx", ".vmdk", ".vdi", ".qcow2")
}

// IsVMDiskName is true when the file name has the extension of a virtual machine disk.
func IsVMDiskName(name string) bool {
	return extGroup[strings.ToLower(filepath.Ext(name))] == GroupVMDisk
}

// Rec is the compact record of a folder. It never has one entry for each file: only totals and a small
// sample of names.
type Rec struct {
	Size  int64 // bytes of the files (online-only files count 0)
	Files int64
	Dirs  int64 // sub folders
	// Secrets counts the files and the folders in this folder with a secret name (see IsSecretName).
	Secrets int64
	Newest  time.Time
	Ext     [NumGroups]int64
	Sample  []string // at most SampleMax file names
}

// AddFile adds one file to the record.
func (r *Rec) AddFile(name string, size int64, mod time.Time) {
	r.Size += size
	r.Files++
	if mod.After(r.Newest) {
		r.Newest = mod
	}
	r.Ext[extGroup[strings.ToLower(filepath.Ext(name))]]++
	if len(r.Sample) < SampleMax {
		r.Sample = append(r.Sample, name)
	}
}

// Merge adds the record o to r.
func (r *Rec) Merge(o *Rec) {
	r.Size += o.Size
	r.Files += o.Files
	r.Dirs += o.Dirs
	r.Secrets += o.Secrets
	if o.Newest.After(r.Newest) {
		r.Newest = o.Newest
	}
	for i := range r.Ext {
		r.Ext[i] += o.Ext[i]
	}
	for _, n := range o.Sample {
		if len(r.Sample) >= SampleMax {
			break
		}
		r.Sample = append(r.Sample, n)
	}
}
