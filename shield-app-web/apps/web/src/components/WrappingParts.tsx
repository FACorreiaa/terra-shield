import type { ReactElement } from "react";
import { Fragment } from "react";

const PART = " · ";

/**
 * "A · B · C" that wraps between its parts only. The space before each dot stays outside the unbroken
 * part: inside it, the line has nowhere to break and runs out of its box.
 */
function WrappingParts({ text }: { text: string }): ReactElement {
  return (
    <>
      {text.split(PART).map((part, index) => (
        <Fragment key={part}>
          {index === 0 ? "" : " "}
          <span className="whitespace-nowrap">{index === 0 ? part : `· ${part}`}</span>
        </Fragment>
      ))}
    </>
  );
}

export { WrappingParts };
