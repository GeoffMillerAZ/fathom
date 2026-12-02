### Fixed

- Map hooks skip repository identity lookup and its Git subprocess when the threads log has no map headers. Hooks still resolve repository ownership when map headers are present.
