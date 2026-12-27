package schema

// D-ROLE-7: caller-side inputs, before host resolution.
#NodeRequest:       {identity!: #Ref}                                            @owner(core)
#BuildRequest:      {identity!: #Ref, form!: or(_formWord)}                      @owner(core)
#TransitionRequest: {identity!: #Ref, to!: or(_targetStateWord)}                 @owner(core)
#CopyRequest:       {identity!: #Ref, #CopyFields...}                            @go(-) @owner(core) // gengotypes: hand-written CopyRequest (spec/union_types.go)
#LogRequest:        {identity!: #Ref, follow: *false | bool}                     @owner(core)
#CaptureRequest:    {identity!: #Ref, capture: *"filesystem" | or(_captureWord)} @owner(core)
#RestoreRequest:    {identity!: #Ref, from!: #Ref}                               @owner(core) // `from`: a capture of the deployment it returns to (D-CAPTURE-5)
