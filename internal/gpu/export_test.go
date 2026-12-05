package gpu

// DamageByGroups makes the tracker measure every picture that has groups by its groups, however
// few operations it has, so that the tests of the groups need no picture of more than
// maxPictureItems operations.
func DamageByGroups(t *DamageTracker) { t.groupsOver = 0 }
