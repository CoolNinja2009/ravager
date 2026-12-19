package scan

import (
	"path/filepath"
	"sort"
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
	// Sample has at most SampleMax different file names of the tree: the names with the smallest SampleHash, in
	// the order of the hash. Thus the sample does not depend on the order of the walk, and a scan and a clean
	// give the same names to the name network (internal/rank).
	Sample  []string
	sampleH []uint64 // the SampleHash of each name of Sample
}

// SampleHash is the hash that selects the names of a sample: FNV-1a with 64 bits over the UTF-8 bytes of the
// name. The training tools (train/) use the same function.
func SampleHash(name string) uint64 {
	h := uint64(14695981039346656037)
	for i := 0; i < len(name); i++ {
		h ^= uint64(name[i])
		h *= 1099511628211
	}
	return h
}

// addSample puts a name in the sample when its hash is small enough. A name that is in the sample already is
// not added again.
func (r *Rec) addSample(name string, h uint64) {
	n := len(r.sampleH)
	if n >= SampleMax && h >= r.sampleH[n-1] {
		return
	}
	i := sort.Search(n, func(i int) bool { return r.sampleH[i] >= h })
	for k := i; k < n && r.sampleH[k] == h; k++ {
		if r.Sample[k] == name {
			return
		}
	}
	if n < SampleMax {
		r.Sample = append(r.Sample, "")
		r.sampleH = append(r.sampleH, 0)
	} else {
		n--
	}
	copy(r.Sample[i+1:], r.Sample[i:n])
	copy(r.sampleH[i+1:], r.sampleH[i:n])
	r.Sample[i], r.sampleH[i] = name, h
}

// AddFile adds one file to the record.
func (r *Rec) AddFile(name string, size int64, mod time.Time) {
	r.Size += size
	r.Files++
	if mod.After(r.Newest) {
		r.Newest = mod
	}
	r.Ext[extGroup[strings.ToLower(filepath.Ext(name))]]++
	r.addSample(name, SampleHash(name))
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
	for i, n := range o.Sample {
		r.addSample(n, o.sampleH[i])
	}
}
