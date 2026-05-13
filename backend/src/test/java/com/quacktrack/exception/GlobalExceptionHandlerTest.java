package com.quacktrack.exception;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import java.io.IOException;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.http.converter.HttpMessageNotWritableException;
import org.springframework.stereotype.Controller;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.ResponseBody;

class GlobalExceptionHandlerTest {

    @Test
    void unhandledExceptionReturnsGenericMessage() throws Exception {
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new ExplodingController())
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();

        mockMvc.perform(get("/explode"))
                .andExpect(status().isInternalServerError())
                .andExpect(jsonPath("$.message").value("Unexpected server error"));
    }

    @Test
    void clientAbortWriteFailureReturnsNoContent() {
        var response = new GlobalExceptionHandler().handleResponseWriteFailure(
                new HttpMessageNotWritableException("Could not write JSON", new IOException("Broken pipe"))
        );

        assertEquals(HttpStatus.NO_CONTENT, response.getStatusCode());
    }

    @Controller
    private static class ExplodingController {
        @GetMapping("/explode")
        @ResponseBody
        String explode() {
            throw new IllegalStateException("database password leaked in stack");
        }
    }
}
