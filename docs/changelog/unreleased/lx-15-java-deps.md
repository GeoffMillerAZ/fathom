### Added

- The standalone dependency library reads Java imports (dialect `java`, unmeasured). It binds a single-type, nested or static single-member import to the one tracked file in an admitted Maven source root that declares its type, and reports every other import, wildcard, same-package use and inline qualified name as an unknown.
