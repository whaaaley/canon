# files

Lists the files under a root, resolving the root itself, honoring canon's `ignore` globs and, when asked, `.gitignore` files, and skipping symlinks inside the tree.

It leaves out running git: it reads the tree as it is on disk.
