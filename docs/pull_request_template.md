## Change

<!-- What changes for users or contributors? Link the issue and explain how to reproduce the result. -->

## User’s Guide

<!-- List affected chapters and appendices, or explain why readers are unaffected.
     Check the README and website quick starts, recordings and screenshots.
     Note any follow-up or physical checks still needed. -->

## Verification

<!-- List the platform, commands, results and any skipped or blocked checks. -->
<!-- For UI changes include an 80×25 capture and describe larger and compact layouts. -->
<!-- Distinguish tcell simulations, real terminal input and live Delve sessions. -->

<!-- For changes to identifiers, limits or sentinels, follow "Named identifiers and constants"
     in docs/CONTRIBUTING.md. Remove this item if it does not apply. -->
- [ ] I reused or defined named values in the owning package and verified the affected callers and tests.

## Performance and resource use

<!-- Follow "Performance requirements" in docs/CONTRIBUTING.md.
     For no runtime impact, give a one-line reason.
     Otherwise describe the affected workflows and how you checked them.
     For sensitive paths, include the baseline and candidate revisions,
     workload, environment, commands, medians and ranges. Separate simulated
     screens, packaged terminal runs and live tools. Explain regressions,
     any missing evidence and the decision or follow-up needed. -->
- [ ] I reported the impact on affected workflows with measurements where required, or explained why runtime is unaffected.

## Regression risk

<!-- Which existing workflows could break? Describe the tests that protect them, including failure or cancellation where relevant. -->
