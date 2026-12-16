/* The app's program: opens the lss interface (or the one already running)
   without a Terminal window. A compiled program rather than a shell script,
   so the app can be signed and notarized like any other. */
#include <unistd.h>

int main(void) {
  char *args[] = {"lss", "ui", "--background", 0};
  execv("/usr/local/bin/lss", args);
  return 127; /* lss is not installed */
}
