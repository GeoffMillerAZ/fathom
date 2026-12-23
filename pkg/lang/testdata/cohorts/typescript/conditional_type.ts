type Item<T> = T extends (infer U)[] ? U : T;
