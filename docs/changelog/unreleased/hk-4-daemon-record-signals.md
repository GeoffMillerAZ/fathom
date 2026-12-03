### Fixed

- A daemon accepts stop signals as soon as its record is visible. An unmanaged daemon removes its record and uses the signal's exit code. A managed daemon drains and exits successfully.
