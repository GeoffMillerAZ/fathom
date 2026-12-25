class A
{
    int F(int v)
    {
        return v switch { 1 => 2, _ => 3 };
    }
}
