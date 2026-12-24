package updater

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	codesignTool   = "/usr/bin/codesign"
	signatureLimit = 2 * time.Minute // for one whole check
)

var (
	errOtherDeveloper = errors.New("the update isn't signed by this app's developer")

	teamIDFormat = regexp.MustCompile(`^[A-Z0-9]{10}$`)
	// What may go into a code requirement: nothing that could end the quoted string.
	bundleIDFormat = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)
)

// signatures is how the updater learns who signed an app; tests use a fake.
type signatures interface {
	// teamID is the Team ID in the signature of the app at bundle, or "" when it has
	// none, as in a local ad-hoc build.
	teamID(ctx context.Context, bundle string) (string, error)
	// verifyArchive returns nil only for a tar that holds one app with this identifier,
	// signed with the Developer ID of this team.
	verifyArchive(ctx context.Context, tarPath, team, identifier string) error
}

// verifyUpdate returns nil if the unpacked archive at tarPath may be installed: it's
// signed by the developer of the running app, or the running app has no Team ID to
// compare with. Every error is a refusal.
func (u *Updater) verifyUpdate(ctx context.Context, tarPath, version string) error {
	ctx, cancel := context.WithTimeout(ctx, signatureLimit)
	defer cancel()
	team, err := u.signatures.teamID(ctx, filepath.Join(u.exeDir, "..", ".."))
	if err != nil {
		return fmt.Errorf("can't read this app's own signature: %w", err)
	}
	if team == "" {
		if u.Log != nil {
			u.Log("event", "update-signature-skipped", "version", version, "reason", "this copy has no Team ID")
		}
		return nil
	}
	return u.signatures.verifyArchive(ctx, tarPath, team, u.Info.Identifier)
}

// codesign is the real signatures. Its errors never repeat the tool's output, which can
// name the developer.
type codesign struct{}

func (codesign) teamID(ctx context.Context, bundle string) (string, error) {
	out, err := exec.CommandContext(ctx, codesignTool, "--display", "--verbose=2", bundle).CombinedOutput()
	if err != nil {
		if exitCode(err) == 1 && strings.Contains(string(out), "code object is not signed at all") {
			return "", nil
		}
		return "", fmt.Errorf("codesign: %w", err)
	}
	team := ""
	for line := range strings.Lines(string(out)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "TeamIdentifier="); ok {
			team = v
		}
	}
	switch {
	case team == "not set":
		return "", nil
	case !teamIDFormat.MatchString(team):
		return "", errors.New("codesign shows no usable Team ID")
	}
	// Only a valid signature vouches for its Team ID.
	if err := exec.CommandContext(ctx, codesignTool, "--verify", bundle).Run(); err != nil {
		return "", fmt.Errorf("it is not valid: codesign: %w", err)
	}
	return team, nil
}

func (codesign) verifyArchive(ctx context.Context, tarPath, team, identifier string) error {
	requirement, err := developerRequirement(team, identifier)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "usage-window-starter-update-") // only this user can open it
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	app, err := unpackApp(ctx, tarPath, dir)
	if err != nil {
		return fmt.Errorf("unpacking the update: %w", err)
	}
	return verifyApp(ctx, app, requirement)
}

// verifyApp returns nil if the code at app has an intact signature that meets requirement.
func verifyApp(ctx context.Context, app, requirement string) error {
	err := exec.CommandContext(ctx, codesignTool, "--verify", "--deep", "--strict", "-R="+requirement, app).Run()
	if ctx.Err() != nil {
		return fmt.Errorf("checking the update's signature: %w", ctx.Err())
	}
	switch code := exitCode(err); {
	case err == nil:
		return nil
	case code == 1 || code == 3: // not signed or changed since; signed, but not as required
		return errOtherDeveloper
	}
	return fmt.Errorf("checking the update's signature: codesign: %w", err)
}

// exitCode is the exit code of a command that ran and failed, or -1.
func exitCode(err error) int {
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode()
	}
	return -1
}

// developerRequirement is the code requirement for the app with this identifier, signed
// with a Developer ID Application certificate that Apple issued to this team. The two
// numbered fields are Apple's marks for the Developer ID authority and for its
// application certificates.
func developerRequirement(team, identifier string) (string, error) {
	if !teamIDFormat.MatchString(team) || !bundleIDFormat.MatchString(identifier) {
		return "", errors.New("this app's Team ID or identifier is malformed")
	}
	return fmt.Sprintf(`anchor apple generic and identifier "%s"`+
		` and certificate 1[field.1.2.840.113635.100.6.2.6] exists`+
		` and certificate leaf[field.1.2.840.113635.100.6.1.13] exists`+
		` and certificate leaf[subject.OU] = "%s"`, identifier, team), nil
}

// unpackApp extracts the tar into dir, which must be empty, and returns the path of the
// app in it. The archive must hold one .app folder and nothing beside it, since the
// app's signature says nothing about other files.
func unpackApp(ctx context.Context, tarPath, dir string) (string, error) {
	f, err := os.Open(tarPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	root, err := os.OpenRoot(dir) // refuses to write outside dir, also through a link
	if err != nil {
		return "", err
	}
	defer root.Close()

	r := tar.NewReader(f)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if err := unpackEntry(root, h, r); err != nil {
			return "", err
		}
	}

	top, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	if len(top) != 1 || !top[0].IsDir() || !strings.HasSuffix(top[0].Name(), ".app") {
		return "", errors.New("the archive doesn't hold exactly one app")
	}
	return filepath.Join(dir, top[0].Name()), nil
}

func unpackEntry(root *os.Root, h *tar.Header, content io.Reader) error {
	if !staysInside(h.Name) {
		return fmt.Errorf("unsafe path %q in the archive", h.Name)
	}
	name := path.Clean(h.Name)
	if h.Typeflag == tar.TypeDir {
		return root.MkdirAll(name, 0o700)
	}
	if err := root.MkdirAll(path.Dir(name), 0o700); err != nil {
		return err
	}
	switch h.Typeflag {
	case tar.TypeReg:
		// O_EXCL: a second entry for the same file is refused, so there's no doubt about
		// which one was checked.
		out, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, h.FileInfo().Mode().Perm()|0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, content)
		return errors.Join(err, out.Close())
	case tar.TypeSymlink:
		if path.IsAbs(h.Linkname) || !filepath.IsLocal(path.Join(path.Dir(name), h.Linkname)) {
			return fmt.Errorf("unsafe link %q in the archive", h.Name)
		}
		return root.Symlink(h.Linkname, name)
	}
	return fmt.Errorf("unsupported entry %q in the archive", h.Name)
}

// staysInside reports whether an archive path is relative and never steps up a folder.
func staysInside(name string) bool {
	return filepath.IsLocal(name) && !slices.Contains(strings.Split(name, "/"), "..")
}
