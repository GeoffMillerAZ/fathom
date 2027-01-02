### Added

- CloudFormation extraction now reports the owner, line and reason for undeclared literal names in Ref, GetAtt, DependsOn, Condition and If sites in resources and outputs. The report withholds operand text. The authored graph still links only to declared targets.
