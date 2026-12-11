# Testing a restore

How to move the restore key to a "new device" and check that the app signs in by itself.
This works the same on an emulator and on a real device. See the official [testing guide](https://developer.android.com/identity/sign-in/test-restore-credentials) for more.

## Before you start

- Use a device or emulator with **Google Play** (an emulator system image named "Google Play", not just "Google APIs").
- In **Settings > Google**, sign in with a Google Account. Backups go to this account.
- In **Settings > Security**, set a screen lock (PIN, pattern or password). Without one, the app creates a restore key that is not backed up to the cloud, and a cloud restore finds no key.
- Start the server and install the app as described in the [README](../README.md).

To start an emulator from the terminal:

```sh
emulator -list-avds
emulator -avd <AVD name>
```

To open the app, find **Restore Credentials Demo** in the app list (swipe up on the home screen), or run:

```sh
adb shell am start -n com.example.restorecredentials/.MainActivity
```

## Steps

1. In the app, enter a user name and tap **Sign in**. The log shows `Created restore key ...`.
2. Back up, reinstall the app and restore. A running emulator is just another device to `adb`, so these commands work on it too.

   ```sh
   adb shell bmgr enable true
   adb shell bmgr backupnow com.example.restorecredentials
   adb uninstall com.example.restorecredentials
   (cd android && ./gradlew installDebug)   # do not launch the app yet
   adb shell bmgr list sets
   adb shell bmgr restore <token> com.example.restorecredentials
   ```

   Reinstalling on the same device stands in for moving to a new one.
3. Launch the app. The log shows `Signed in as ... with restore key ...`.
4. Tap **Sign out**. The restore key is deleted on the device and deactivated on the server, so after another backup and restore the app no longer signs in by itself.

### Which token to use

`bmgr list sets` prints one line per backup set, in the form `<token> : <device name>`. The token is the hex string on the left.

If it prints `No restore sets`, the backup is not listed yet. Wait a few minutes and run it again, or use the device's current set, shown on the `Current:` line of:

```sh
adb shell dumpsys backup | grep Current:
```

### With Android Studio

Instead of the `bmgr` commands:

1. Open `android/` in Android Studio and select the device.
2. Choose **Backup App Data**, pick **Cloud** or **Device to Device**, and click OK.
3. Set **Run > Edit Configurations > Launch** to **Nothing**, then reinstall the app.
4. Choose **Restore App Data** and pick the backup.

## When something goes wrong

| Symptom | What to check |
| --- | --- |
| The app logs `No restore key on this device` | The backup has no restore key: check the screen lock and Google Account, and back up again after signing in |
| The server logs `Error validating origin` | Set `ANDROID_ORIGINS` to the `Received:` origin in the log |
| `installDebug` fails with `No connected devices!` | Start an emulator or connect a device (`adb devices`) |
| The build fails in `jlink` | Gradle must run on JDK 17; see the README |
