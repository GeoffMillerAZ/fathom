### Fixed

- Every SQL function and procedure is now named once: procedures are read, and a return type or a `RETURNS TABLE` column is no longer a symbol.
- A routine head that is not read makes the file incomplete with its line. Re-extract previously indexed `.sql` files.
