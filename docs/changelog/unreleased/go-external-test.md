### Changed

- A Go external test file (`package x_test` beside `package x`) no longer reads incomplete for its package clause. It gets an import edge to its own directory, implied when no statement writes it.
