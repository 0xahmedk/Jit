package main

import (
	"crypto/sha1"
	"fmt"
	"io/fs"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: jit <command>")
		return
	}

	switch os.Args[1] {
	case "init":
		initRepo()
	case "add":
		if len(os.Args) < 3 {
			fmt.Println("Usage: jit add <file>")
			return
		}
		addFile(os.Args[2])
	case "commit":
		message := parseCommitMessage()
		if message == "" {
			fmt.Println("Usage: jit commit -m <message>")
			return
		}
		commit(message)
	case "log":
		showLog()
	case "cat-file":
		if len(os.Args) < 3 {
			fmt.Println("Usage: jit cat-file <sha>")
			return
		}
		catFile(os.Args[2])
	case "branch":
		if len(os.Args) == 2 {
			listBranches()
		} else {
			createBranch(os.Args[2])
		}
	case "checkout":
		if len(os.Args) < 3 {
			fmt.Println("Usage: jit checkout <branch>")
			return
		}
		checkoutBranch(os.Args[2])
	default:
		fmt.Println("Unknown command:", os.Args[1])
	}
}

func initRepo() {
	dirs := []string{
		".jit",
		filepath.Join(".jit", "objects"),
		filepath.Join(".jit", "refs", "heads"),
	}

	for _, d := range dirs {
		if err := os.MkdirAll(d, 0755); err != nil {
			fmt.Println("Error creating directory:", err)
			return
		}
	}

	headPath := filepath.Join(".jit", "HEAD")
	if err := os.WriteFile(headPath, []byte("ref: refs/heads/master\n"), 0644); err != nil {
		fmt.Println("Error writing HEAD:", err)
		return
	}

	fmt.Println("Initialized empty jit repository in .jit/")
}

func addFile(filename string) {
	data, err := ioutil.ReadFile(filename)
	if err != nil {
		fmt.Println("Error reading file:", err)
		return
	}

	sha := writeObject("blob", data)
	fmt.Printf("Added %s as blob %s\n", filename, sha)
}

func commit(message string) {
	// Build tree object from working dir
	treeEntries := []string{}
	filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || strings.HasPrefix(path, ".jit") {
			return nil
		}

		data, _ := ioutil.ReadFile(path)
		sha := writeObject("blob", data)
		treeEntries = append(treeEntries, fmt.Sprintf("%s %s", sha, path))
		return nil
	})

	treeContent := strings.Join(treeEntries, "\n")
	treeSha := writeObject("tree", []byte(treeContent))

	// Parent commit?
	parent := readRef("refs/heads/master")

	commitContent := fmt.Sprintf("tree %s\n", treeSha)
	if parent != "" {
		commitContent += fmt.Sprintf("parent %s\n", parent)
	}
	commitContent += fmt.Sprintf("date %s\n", time.Now().Format(time.RFC3339))
	commitContent += fmt.Sprintf("\n%s\n", message)

	commitSha := writeObject("commit", []byte(commitContent))

	// Update refs/heads/master
	refPath := filepath.Join(".jit", "refs", "heads", "master")
	_ = ioutil.WriteFile(refPath, []byte(commitSha), 0644)

	fmt.Printf("Committed as %s\n", commitSha)
}

func showLog() {
	commitSha := readRef("refs/heads/master")
	for commitSha != "" {
		obj := readObject(commitSha)
		lines := strings.Split(string(obj), "\n")

		fmt.Printf("commit %s\n", commitSha)

		var parent, date, message string
		for _, line := range lines {
			if strings.HasPrefix(line, "parent") {
				parent = strings.TrimSpace(strings.TrimPrefix(line, "parent"))
			} else if strings.HasPrefix(line, "date") {
				date = strings.TrimSpace(strings.TrimPrefix(line, "date"))
			} else if len(strings.TrimSpace(line)) > 0 && !strings.HasPrefix(line, "tree") {
				message += line + "\n"
			}
		}

		fmt.Printf("Date:   %s\n\n", date)
		fmt.Printf("    %s\n\n", strings.TrimSpace(message))

		commitSha = parent
	}
}

func catFile(sha string) {
	data := readObject(sha)
	fmt.Printf("%s\n", string(data))
}

func writeObject(typ string, data []byte) string {
	header := fmt.Sprintf("%s %d\u0000", typ, len(data))
	store := append([]byte(header), data...)

	hash := sha1.Sum(store)
	sha := fmt.Sprintf("%x", hash[:])

	dir := filepath.Join(".jit", "objects", sha[:2])
	file := filepath.Join(dir, sha[2:])
	os.MkdirAll(dir, 0755)
	_ = ioutil.WriteFile(file, store, 0644)

	return sha
}

func readObject(sha string) []byte {
	dir := filepath.Join(".jit", "objects", sha[:2])
	file := filepath.Join(dir, sha[2:])
	data, err := ioutil.ReadFile(file)
	if err != nil {
		fmt.Println("Error reading object:", err)
		return nil
	}
	return data
}

func readRef(ref string) string {
	path := filepath.Join(".jit", ref)
	data, err := ioutil.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func parseCommitMessage() string {
	for i, arg := range os.Args {
		if arg == "-m" && i+1 < len(os.Args) {
			return os.Args[i+1]
		}
	}
	return ""
}


func createBranch(name string) {
	commitSha := readRef("refs/heads/master")
	if commitSha == "" {
		fmt.Println("No commits yet, cannot branch")
		return
	}

	path := filepath.Join(".jit", "refs", "heads", name)
	if err := ioutil.WriteFile(path, []byte(commitSha), 0644); err != nil {
		fmt.Println("Error creating branch:", err)
		return
	}
	fmt.Println("Created branch", name)
}

func listBranches() {
	refsPath := filepath.Join(".jit", "refs", "heads")
	files, err := ioutil.ReadDir(refsPath)
	if err != nil {
		fmt.Println("Error reading branches:", err)
		return
	}

	currentBranch := currentBranch()
	for _, f := range files {
		name := f.Name()
		prefix := "  "
		if name == currentBranch {
			prefix = "* "
		}
		fmt.Println(prefix + name)
	}
}

func checkoutBranch(name string) {
	path := filepath.Join(".jit", "refs", "heads", name)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		fmt.Println("Branch does not exist:", name)
		return
	}

	// update HEAD
	headPath := filepath.Join(".jit", "HEAD")
	ref := fmt.Sprintf("ref: refs/heads/%s\n", name)
	if err := ioutil.WriteFile(headPath, []byte(ref), 0644); err != nil {
		fmt.Println("Error writing HEAD:", err)
		return
	}

	fmt.Println("Switched to branch", name)
}

func currentBranch() string {
	data, err := ioutil.ReadFile(".jit/HEAD")
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(data))
	if strings.HasPrefix(line, "ref: ") {
		return filepath.Base(line[5:])
	}
	return ""
}