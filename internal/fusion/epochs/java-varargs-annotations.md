A Java file with a type annotation before varargs (`Object @Nullable ... args`) now parses without error. Its symbols and call edges were read around syntax errors, so re-extract `.java` files.
