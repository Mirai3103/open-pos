# App-specific R8 keep rules.
#
# Compose, Kotlin, AndroidX and kotlinx.serialization publish their own consumer
# rules. Add a rule here only for an entry point we own that R8 cannot see
# (reflection, platform callbacks, or JNI), with a comment naming that entry point.
