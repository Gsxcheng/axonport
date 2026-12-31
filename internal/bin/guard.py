# Put in place by AxonPort while a program works in a project folder. Nothing in
# there is deleted: it is moved to one folder in it, which only the user empties.
def _axonport_guard():
    import errno, json, os, re, shutil, sys, threading

    opt = json.loads("OPTIONS")
    windows, mac = os.name == "nt", sys.platform == "darwin"
    real = {n: getattr(os, n) for n in ("rename", "unlink", "rmdir")}
    rmtree, shift, own = shutil.rmtree, shutil.move, threading.local()
    deleting, guarded = re.compile(opt["deleting"], re.I), re.compile(opt["guarded"], re.I)
    how = f"Nothing in the project folder can be deleted by you. Move it to the folder \"{opt['bin']}\" in there instead; only the user empties that."

    def fold(p):
        return os.path.normcase(p) if windows else p.lower() if mac else p

    def plain(p):
        p = os.path.abspath(p)
        return p[4:] if windows and p.startswith("\\\\?\\") and p[5:6] == ":" else p

    def full(p):  # a link itself, not where it leads
        p = plain(p)
        try:
            return os.path.join(plain(os.path.realpath(os.path.dirname(p))), os.path.basename(p))
        except OSError:
            return p

    project = plain(opt["project"])
    roots = {fold(project), fold(plain(os.path.realpath(project)))}

    def under(p, roots):
        p = fold(p)
        return any(p == r or p.startswith(r.rstrip(os.sep) + os.sep) for r in roots)

    def where(path, dir_fd=None):
        """The whole path when it is in the project, or None."""
        try:
            p = os.fsdecode(path)
        except TypeError:
            return None
        if dir_fd not in (None, -1) and not os.path.isabs(p):
            try:
                if mac:
                    import fcntl
                    at = os.fsdecode(fcntl.fcntl(dir_fd, 50, bytes(1024)).split(b"\0")[0])
                else:
                    at = os.readlink(f"/proc/self/fd/{dir_fd}")
                p = os.path.join(at, p)
            except OSError:
                return None
        for q in (full(p), plain(p)):
            if under(q, roots):
                return q
        return None

    def inside(p):  # the part of the path below the project
        for r in roots:
            if under(p, {r}):
                return p[len(r):].strip(os.sep)
        return ""

    def refuse(p):
        raise PermissionError(errno.EACCES, how, p)

    def ours(f, *a):
        own.on = True
        try:
            return f(*a)
        finally:
            own.on = False

    def lock(rel):  # what Git makes and takes away again at every step
        parts = rel.split(os.sep)
        return ".git" in parts[:-1] and parts[-1].endswith(".lock")

    def move(p):
        rel = inside(p)
        if not rel or fold(rel.split(os.sep)[0]) == fold(opt["bin"]):
            refuse(p)
        os.lstat(p)  # says so when it is not there
        to = os.path.join(p[:len(p) - len(rel)], opt["bin"], rel)
        try:
            os.makedirs(os.path.dirname(to), exist_ok=True)
        except (FileExistsError, NotADirectoryError):
            to = os.path.join(p[:len(p) - len(rel)], opt["bin"], os.path.basename(p))
        stem, end = os.path.splitext(to)
        n = 1
        while os.path.lexists(to):
            n += 1
            to = f"{stem} ({n}){end}"
        ours(real["rename"], p, to)
        if opt["tell"]:
            print(f"AxonPort: {p} was not deleted but moved to {to}")

    def unlink(path, *, dir_fd=None):
        p = where(path, dir_fd)
        if p is None or os.path.isdir(p) and not os.path.islink(p) or lock(inside(p)):
            return ours(lambda: real["unlink"](path, dir_fd=dir_fd))
        move(p)

    def remove_tree(path, *a, **more):
        p = where(path, more.get("dir_fd"))
        if p is None or os.path.islink(p) or not os.path.isdir(p):
            return rmtree(path, *a, **more)
        try:
            return real["rmdir"](p)  # nothing is lost with an empty folder
        except OSError:
            pass
        try:
            move(p)
        except OSError as e:
            if more.get("ignore_errors") or a and a[0]:
                return
            if more.get("onexc"):
                return more["onexc"](os.unlink, path, e)
            old = more.get("onerror") or (a[1] if len(a) > 1 else None)
            if old:
                return old(os.unlink, path, sys.exc_info())
            raise

    remove_tree.avoids_symlink_attacks = getattr(rmtree, "avoids_symlink_attacks", False)

    def carry(src, dst, *a, **more):
        # Over a file that is there, Windows would copy it and then delete it.
        if windows and where(src) and where(dst) and os.path.isfile(src) and os.path.isfile(dst):
            os.replace(src, dst)
            return dst
        return shift(src, dst, *a, **more)

    def command(parts, cwd=None):
        if isinstance(parts, (list, tuple)):
            parts = [os.fsdecode(x) if isinstance(x, (str, bytes, os.PathLike)) else str(x) for x in parts]
            parts = " ".join([re.split(r"[\\/]", parts[0])[-1]] + parts[1:]) if parts else ""
        elif not isinstance(parts, str):
            parts = os.fsdecode(parts)
        if not guarded.search(parts) and deleting.search(parts) and (where(cwd or os.getcwd()) or any(r in fold(parts) for r in roots)):
            raise PermissionError(errno.EACCES, "This command deletes. " + how)

    # For what holds on to the functions of the system itself.
    def hook(event, args):
        if event == "os.remove":
            if not getattr(own, "on", False):
                p = where(*args[:2])
                if p and not lock(inside(p)):
                    refuse(p)
        elif event == "os.rename":
            if not getattr(own, "on", False):
                p = where(args[0], args[2])
                if p and (not where(args[1], args[3]) or not inside(p) or fold(inside(p)) == fold(opt["bin"])):
                    raise PermissionError(errno.EACCES, "This would take it out of the project folder. " + how, p)
        elif event == "subprocess.Popen":
            command(args[1], args[2])
        elif event == "os.system":
            command(args[0])
        elif event in ("os.exec", "os.posix_spawn"):
            command(list(args[1]))

    class Built:  # like what it replaces, this does not turn into a method in a class; up to 3.10 pathlib has one
        def __call__(self, path, *, dir_fd=None):
            return unlink(path, dir_fd=dir_fd)

    os.unlink = os.remove = Built()
    shutil.rmtree, shutil.move = remove_tree, carry
    sys.addaudithook(hook)


_axonport_guard()
del _axonport_guard
