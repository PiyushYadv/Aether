import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { VariableValue } from "./variables-panel";

describe("VariableValue", () => {
  it("shows plain values", () => {
    render(<VariableValue variable={{ key: "LOG_LEVEL", value: "debug", is_secret: false, updated_at: "" }} />);
    expect(screen.getByText("debug")).toBeInTheDocument();
  });

  it("masks secrets and never renders a value", () => {
    const { container } = render(<VariableValue variable={{ key: "TOKEN", value: "should-not-render", is_secret: true, updated_at: "" }} />);
    expect(container).not.toHaveTextContent("should-not-render");
    expect(screen.getByTitle("Secret values are write-only")).toBeInTheDocument();
  });
});
