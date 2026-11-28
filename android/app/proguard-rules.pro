# Generated protobuf-lite messages are read and written through reflection on
# their fields, and connect-kotlin finds a message's parser by calling its
# static getDefaultInstance reflectively.
-keepclassmembers class * extends com.google.protobuf.GeneratedMessageLite {
    <fields>;
    public static ** getDefaultInstance();
}
