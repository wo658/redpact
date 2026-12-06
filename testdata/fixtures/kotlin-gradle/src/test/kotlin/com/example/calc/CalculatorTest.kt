package com.example.calc

import kotlin.test.Test
import kotlin.test.assertEquals

class CalculatorTest {
    @Test
    fun `adds two numbers`() {
        assertEquals(3, Calculator.add(1, 2))
    }

    @Test
    fun subtracts() {
        assertEquals(1, Calculator.sub(3, 2))
    }
}
