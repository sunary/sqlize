CREATE TABLE [dbo].[person] (
 [id] [int] IDENTITY(1,1) NOT NULL PRIMARY KEY,
 [name] [nvarchar](64) NULL,
 [age] [int] NULL,
 [is_female] [bit] NULL,
 [created_at] [datetime] NULL
);
GO
CREATE UNIQUE INDEX [idx_name_age] ON [dbo].[person]([name], [age]);
